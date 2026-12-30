package operations

import (
	"context"
	"fmt"
	"github.com/eryajf/dbx-plugin-k8s/internal/kube"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sort"
)

func metrics(ctx context.Context, c *kube.Client, r Request) (any, error) {
	if c.Dynamic == nil {
		return nil, fmt.Errorf("dynamic client is unavailable")
	}
	resource := r.Resource
	if resource == "" {
		resource = "pods"
	}
	if resource != "nodes" && resource != "pods" {
		return nil, fmt.Errorf("metrics supports nodes and pods")
	}
	api := c.Dynamic.Resource(schema.GroupVersionResource{Group: "metrics.k8s.io", Version: "v1beta1", Resource: resource})
	if c.NamespaceScoped() {
		if resource != "pods" { return nil, fmt.Errorf("node metrics are unavailable in Allowed namespaces mode") }
		return c.ScopedList(ctx,schema.GroupVersionResource{Group:"metrics.k8s.io",Version:"v1beta1",Resource:"pods"},r.Namespace,metav1.ListOptions{})
	}
	if resource == "pods" {
		return api.Namespace(r.Namespace).List(ctx, metav1.ListOptions{})
	}
	return api.List(ctx, metav1.ListOptions{})
}

func recentEvents(ctx context.Context, c *kube.Client, r Request) (any, error) {
	limit := r.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	names, err := c.ListNamespaces(r.Namespace)
	if err != nil { return nil,err }
	items := []corev1.Event{}
	for _, ns := range names {
		events, e := c.Core.CoreV1().Events(ns).List(ctx, metav1.ListOptions{Limit:limit})
		if e != nil { return nil,e }
		items = append(items,events.Items...)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].LastTimestamp.After(items[j].LastTimestamp.Time) })
	if int64(len(items)) > limit {
		items = items[:int(limit)]
	}
	return map[string]any{"items": items}, nil
}
func overview(ctx context.Context, c *kube.Client) (any, error) {
	if c.NamespaceScoped() {
		phases := map[string]int{}
		var restarts int32
		total := 0
		for _, ns := range c.AllowedNamespaces {
			pods, err := c.Core.CoreV1().Pods(ns).List(ctx,metav1.ListOptions{})
			if err != nil { return nil,err }
			total += len(pods.Items)
			for _, pod := range pods.Items {
				phases[string(pod.Status.Phase)]++
				for _, status := range pod.Status.ContainerStatuses { restarts += status.RestartCount }
			}
		}
		return map[string]any{"namespaceScoped":true,"allowedNamespaces":c.AllowedNamespaces,"prometheusEnabled":false,"nodes":0,"readyNodes":0,"unschedulableNodes":0,"namespaces":len(c.AllowedNamespaces),"pods":total,"podPhases":phases,"containerRestarts":restarts,"capacity":corev1.ResourceList{},"allocatable":corev1.ResourceList{}},nil
	}
	nodes, err := c.Core.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	pods, err := c.Core.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	namespaces, err := c.Core.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	capacity := corev1.ResourceList{}
	allocatable := corev1.ResourceList{}
	ready := 0
	unschedulable := 0
	for _, n := range nodes.Items {
		for k, v := range n.Status.Capacity {
			q := capacity[k]
			q.Add(v)
			capacity[k] = q
		}
		for k, v := range n.Status.Allocatable {
			q := allocatable[k]
			q.Add(v)
			allocatable[k] = q
		}
		for _, condition := range n.Status.Conditions {
			if condition.Type == corev1.NodeReady && condition.Status == corev1.ConditionTrue {
				ready++
				break
			}
		}
		if n.Spec.Unschedulable {
			unschedulable++
		}
	}
	phases := map[string]int{}
	restarts := int32(0)
	for _, p := range pods.Items {
		phases[string(p.Status.Phase)]++
		for _, s := range p.Status.ContainerStatuses {
			restarts += s.RestartCount
		}
	}
	return map[string]any{"prometheusEnabled": c.Prometheus != nil && c.PrometheusReachable, "nodes": len(nodes.Items), "readyNodes": ready, "unschedulableNodes": unschedulable, "namespaces": len(namespaces.Items), "pods": len(pods.Items), "podPhases": phases, "containerRestarts": restarts, "capacity": capacity, "allocatable": allocatable}, nil
}
