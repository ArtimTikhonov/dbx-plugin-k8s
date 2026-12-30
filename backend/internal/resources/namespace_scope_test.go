package resources

import (
 "context"
 "testing"
 "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
 corev1 "k8s.io/api/core/v1"
)

func TestScopedNamespaceLists(t *testing.T) {
 c := searchClient(pod("one","team-a",nil),pod("two","team-b",nil),pod("hidden","other",nil))
 defer c.Close()
 c.AllowedNamespaces=[]string{"team-a","team-b"}
 out,err:=Handle(context.Background(),c,"resource/list",[]byte(`{"version":"v1","resource":"pods"}`))
 if err!=nil { t.Fatal(err) }
 items:=out.(*unstructured.UnstructuredList).Items
 if len(items)!=2 { t.Fatalf("expected two pods, got %d",len(items)) }
 for _,item:=range items { if item.GetNamespace()=="other" {t.Fatal("out-of-scope pod returned")} }
 out,err=Handle(context.Background(),c,"resource/list",[]byte(`{"version":"v1","resource":"pods","namespace":"team-b"}`))
 if err!=nil || len(out.(*unstructured.UnstructuredList).Items)!=1 {t.Fatalf("single namespace list failed: %v",err)}
 if _,err=Handle(context.Background(),c,"resource/list",[]byte(`{"version":"v1","resource":"pods","namespace":"other"}`)); err==nil {t.Fatal("unexpected namespace accepted")}
 out,err=Namespaces(context.Background(),c)
 if err!=nil || len(out.(*corev1.NamespaceList).Items)!=2 {t.Fatalf("configured namespaces failed: %v",err)}
}
