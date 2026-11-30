package main
import("testing";"os";"path/filepath")
func TestConfig(t *testing.T){r:=t.TempDir();g,e:=config(r);if e!=nil||len(g)!=5{t.Fatal(g,e)};p:=filepath.Join(r,"q2-emuhub","sources.json");os.WriteFile(p,[]byte("[]"),0644);if _,e=config(r);e==nil{t.Fatal("accepted empty config")}}
