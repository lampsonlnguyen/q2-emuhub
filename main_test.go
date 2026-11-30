package main
import("testing";"os";"path/filepath")
func TestConfig(t *testing.T){r:=t.TempDir();g,e:=config(r);if e!=nil||len(g)!=5{t.Fatal(g,e)};p:=filepath.Join(r,"q2-emuhub","sources.json");os.WriteFile(p,[]byte("[]"),0644);if _,e=config(r);e==nil{t.Fatal("accepted empty config")}}

func TestSelection(t *testing.T){r:=t.TempDir();g,e:=config(r);if e!=nil{t.Fatal(e)};saveSelection(r,g[4].ID);if loadSelection(r,g)!=4{t.Fatal("selection not restored")}}
func TestVersionRecord(t *testing.T){r:=t.TempDir();g,e:=config(r);if e!=nil{t.Fatal(e)};g[0].Tag="v1";if e=recordVersion(r,g[0]);e!=nil{t.Fatal(e)};if _,e=os.Stat(versionPath(r,g[0]));e!=nil{t.Fatal(e)}}
