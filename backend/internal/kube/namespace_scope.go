package kube

import (
	"context"
	"fmt"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// This is a browsing preference, never a substitute for server-side RBAC.
func (c *Client) NamespaceScoped() bool { return len(c.AllowedNamespaces) > 0 }

func (c *Client) ListNamespaces(namespace string) ([]string, error) {
	if namespace == "_all" { namespace = "" }
	if !c.NamespaceScoped() { return []string{namespace}, nil }
	if namespace == "" { return append([]string(nil), c.AllowedNamespaces...), nil }
	for _, ns := range c.AllowedNamespaces { if ns == namespace { return []string{ns}, nil } }
	return nil, fmt.Errorf("namespace %q is not configured in Allowed namespaces", namespace)
}

// Configured names are picker entries, not a claim that Namespace GET or LIST is authorized.
func (c *Client) ConfiguredNamespaceList() *corev1.NamespaceList {
	out := &corev1.NamespaceList{TypeMeta: metav1.TypeMeta{APIVersion:"v1", Kind:"NamespaceList"}, Items: []corev1.Namespace{}}
	for _, ns := range c.AllowedNamespaces {
		out.Items = append(out.Items, corev1.Namespace{TypeMeta:metav1.TypeMeta{APIVersion:"v1",Kind:"Namespace"}, ObjectMeta:metav1.ObjectMeta{Name:ns, Annotations:map[string]string{"dbx.io/configured-namespace":"true"}}})
	}
	return out
}

// ScopedList collects independent namespace pages. A cluster-wide continue token
// or resourceVersion cannot be reused across namespaces. Explicit single namespace
// requests retain native pagination and version semantics.
func (c *Client) ScopedList(ctx context.Context, gvr schema.GroupVersionResource, namespace string, opts metav1.ListOptions) (*unstructured.UnstructuredList, error) {
	names, err := c.ListNamespaces(namespace)
	if err != nil { return nil, err }
	api := c.Dynamic.Resource(gvr)
	if len(names) == 1 && namespace != "" && namespace != "_all" {
		return api.Namespace(names[0]).List(ctx,opts)
	}
	if opts.Continue != "" || opts.ResourceVersion != "" { return nil, fmt.Errorf("select a single namespace for pagination or resourceVersion") }
	out := &unstructured.UnstructuredList{Items: []unstructured.Unstructured{}}
	out.SetAPIVersion(gvr.GroupVersion().String())
	if opts.Limit <= 0 { opts.Limit = 500 }
	for _, ns := range names {
		page := opts
		for {
			list, e := api.Namespace(ns).List(ctx,page)
			if e != nil { return out, e }
			if list == nil { return out, fmt.Errorf("namespace %q returned no list", ns) }
			out.SetKind(list.GetKind())
			out.Items = append(out.Items,list.Items...)
			if len(out.Items) > 10000 { return nil, fmt.Errorf("more than 10000 resources; select one namespace or narrow the filter") }
			next := list.GetContinue()
			if next == "" { break }
			if next == page.Continue { return out,fmt.Errorf("unchanged namespace continue token") }
			page.Continue = next
		}
	}
	return out,nil
}
