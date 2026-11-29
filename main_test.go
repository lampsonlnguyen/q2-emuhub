package main

import (
 "archive/zip"
 "bytes"
 "context"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestCatalog(t *testing.T){
 g,e:=loadCatalog();if e!=nil||len(g)!=5{t.Fatalf("%v %v",g,e)}
 a:=app{root:t.TempDir(),games:g,result:map[string]string{}}
 r:=a.reply("42","menu","")
 if !strings.HasPrefix(r,"Q2SPOT/1\n42\tok\trefresh\t\n")||!strings.Contains(r,"Mini Golf\tIn development"){t.Fatal(r)}
 if r=a.reply("43","game","zuma");!strings.Contains(r,"Download and install")||!strings.Contains(r,"devices"){t.Fatal(r)}
 if r=a.reply("44","install","minigolf");!strings.Contains(r,"No published"){t.Fatal(r)}
}
func archive(t *testing.T,files map[string]string)*zip.Reader{
 t.Helper();var b bytes.Buffer;w:=zip.NewWriter(&b)
 for name,data:=range files{f,e:=w.Create(name);if e!=nil{t.Fatal(e)};if _,e=f.Write([]byte(data));e!=nil{t.Fatal(e)}}
 if e:=w.Close();e!=nil{t.Fatal(e)}
 z,e:=zip.NewReader(bytes.NewReader(b.Bytes()),int64(b.Len()));if e!=nil{t.Fatal(e)};return z
}
func TestExtract(t *testing.T){
 elf:=make([]byte,20);copy(elf,[]byte("\x7fELF\x01\x01"));elf[18]=8
 files:=map[string]string{".vortex/q2app":"name=Vortex\ngame=1\n",".vortex/q2-vortex":string(elf)}
 dir:=t.TempDir()
 if e:=extract(context.Background(),archive(t,files),dir,"vortex");e!=nil{t.Fatal(e)}
 if _,e:=os.Stat(filepath.Join(dir,".vortex","q2-vortex"));e!=nil{t.Fatal(e)}
 for _,bad:=range []string{"../escape",".other/file",".vortex/../escape",".vortex/game.ipg"}{
  files[bad]="bad"
  if e:=extract(context.Background(),archive(t,files),t.TempDir(),"vortex");e==nil{t.Fatal("accepted "+bad)}
  delete(files,bad)
 }
 files[".vortex/q2app"]="game=1\nroot=1\n"
 if e:=extract(context.Background(),archive(t,files),t.TempDir(),"vortex");e==nil{t.Fatal("accepted root manifest")}
}
