package main
import("context";"os";"path/filepath";"testing")
func TestUninstallPreservesData(t *testing.T){
 root:=t.TempDir();g:=game{ID:"pico8"};dir:=filepath.Join(root,".pico8");if e:=os.MkdirAll(dir,0755);e!=nil{t.Fatal(e)}
 for _,n:=range []string{"q2app","q2-pico8","save.dat"}{if e:=os.WriteFile(filepath.Join(dir,n),[]byte("keep"),0644);e!=nil{t.Fatal(e)}}
 if e:=uninstallGame(context.Background(),root,g);e!=nil{t.Fatal(e)}
 if installed(root,g){t.Fatal("still installed")}
 matches,e:=filepath.Glob(filepath.Join(root,"q2-emuhub","uninstalled","pico8-*",".pico8","save.dat"));if e!=nil||len(matches)!=1{t.Fatal(matches,e)}
 b,e:=os.ReadFile(matches[0]);if e!=nil||string(b)!="keep"{t.Fatal("save lost")}
}
func TestUninstallRejectsHub(t *testing.T){if uninstallGame(context.Background(),t.TempDir(),game{ID:hubID})==nil{t.Fatal("allowed hub removal")}}
