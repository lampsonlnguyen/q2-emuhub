package main

import (
 "context"
 "fmt"
 "os"
 "path/filepath"
)

// Keep the entire original directory in a recovery folder. Some emulators
// store ROMs and saves inside their hidden launcher directory.
func uninstallGame(ctx context.Context, root string, g game) error {
 if !idRE.MatchString(g.ID) || g.ID == hubID { return fmt.Errorf("invalid emulator id") }
 if e:=ctx.Err(); e!=nil{return e}
 src:=filepath.Join(root,"."+g.ID)
 st,e:=os.Lstat(src); if e!=nil{return e}; if !st.IsDir() || st.Mode()&os.ModeSymlink!=0 || !installed(root,g){return fmt.Errorf("not an installed emulator")}
 // Create a unique directory on the same card so rename is atomic.
 recovery:=filepath.Join(root,"q2-emuhub","uninstalled")
 if e=os.MkdirAll(recovery,0755);e!=nil{return e}
 dst,e:=os.MkdirTemp(recovery,g.ID+"-");if e!=nil{return e}
 if e=ctx.Err();e!=nil{os.Remove(dst);return e}
 if e=os.Rename(src,filepath.Join(dst,"."+g.ID));e!=nil{os.Remove(dst);return e}
 // Version metadata belongs to the removed install, not a future reinstall.
 if e=os.Rename(versionPath(root,g),filepath.Join(dst,"version.json"));e!=nil&&!os.IsNotExist(e){return fmt.Errorf("app archived; version record: %w",e)}
 return nil
}
