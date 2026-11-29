package main

import (
 "bytes"
 "fmt"
 "hash/fnv"
 "image"
 "image/color"
 "image/draw"
 "image/jpeg"
 _ "image/png"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "time"
)

const artDir="/tmp/q2-ipodgames.art"

func artKey(id string) string {
 h:=fnv.New32a()
 _,_=h.Write([]byte("game\t"+id))
 return fmt.Sprintf("%08x.jpg",h.Sum32())
}

func iconJPEG(data []byte)([]byte,error){
 cfg,_,e:=image.DecodeConfig(bytes.NewReader(data))
 if e!=nil{return nil,e}
 if cfg.Width<1||cfg.Height<1||cfg.Width>512||cfg.Height>512{return nil,fmt.Errorf("icon dimensions out of range")}
 src,_,e:=image.Decode(bytes.NewReader(data));if e!=nil{return nil,e}
 dst:=image.NewRGBA(image.Rect(0,0,64,64))
 draw.Draw(dst,dst.Bounds(),image.NewUniform(color.RGBA{35,39,48,255}),image.Point{},draw.Src)
 w,h:=64,64
 if cfg.Width>cfg.Height{h=64*cfg.Height/cfg.Width}else{w=64*cfg.Width/cfg.Height}
 if w<1{w=1};if h<1{h=1}
 scaled:=image.NewRGBA(image.Rect(0,0,w,h))
 for y:=0;y<h;y++{for x:=0;x<w;x++{scaled.Set(x,y,src.At(src.Bounds().Min.X+x*cfg.Width/w,src.Bounds().Min.Y+y*cfg.Height/h))}}
 draw.Draw(dst,image.Rect((64-w)/2,(64-h)/2,(64-w)/2+w,(64-h)/2+h),scaled,image.Point{},draw.Over)
 var out bytes.Buffer
 e=jpeg.Encode(&out,dst,&jpeg.Options{Quality:90})
 return out.Bytes(),e
}

func atomicIcon(path string,data []byte)error{
 f,e:=os.CreateTemp(filepath.Dir(path),".icon-");if e!=nil{return e}
 defer os.Remove(f.Name())
 _,e=f.Write(data);ce:=f.Close();if e!=nil{return e};if ce!=nil{return ce}
 if e=os.Chmod(f.Name(),0644);e!=nil{return e}
 return os.Rename(f.Name(),path)
}

func (a *app) fetchIcon(g game)([]byte,error){
 for _,p:=range []string{"icon.png","card/icon.png"}{
  req,e:=http.NewRequestWithContext(a.ctx,"GET","https://raw.githubusercontent.com/"+g.Repo+"/HEAD/"+p,nil);if e!=nil{return nil,e}
  resp,e:=a.client.Do(req);if e!=nil{return nil,e}
  data,e:=io.ReadAll(io.LimitReader(resp.Body,512*1024+1));resp.Body.Close()
  if e==nil&&resp.StatusCode==200&&len(data)<=512*1024{if b,e:=iconJPEG(data);e==nil{return b,nil}}
 }
 return nil,fmt.Errorf("icon unavailable")
}

func (a *app) loadIcons(){
 if os.MkdirAll(artDir,0755)!=nil{return}
 cache:=filepath.Join(a.root,".ipodgames","icons")
 _=os.MkdirAll(cache,0755)
 // Restore cached artwork before attempting any network requests.
 for _,g:=range a.games{
  name:=artKey(g.ID)
  if b,e:=os.ReadFile(filepath.Join(cache,name));e==nil&&len(b)<65536{
   if cfg,e:=jpeg.DecodeConfig(bytes.NewReader(b));e==nil&&cfg.Width==64&&cfg.Height==64{_=atomicIcon(filepath.Join(artDir,name),b)}
  }
 }
 for _,g:=range a.games{
  if a.ctx.Err()!=nil{return}
  name:=artKey(g.ID)
  if s,e:=os.Stat(filepath.Join(cache,name));e==nil&&time.Since(s.ModTime())>=0&&time.Since(s.ModTime())<24*time.Hour{if _,e=os.Stat(filepath.Join(artDir,name));e==nil{continue}}
  if b,e:=a.fetchIcon(g);e==nil{_=atomicIcon(filepath.Join(cache,name),b);_=atomicIcon(filepath.Join(artDir,name),b)}
 }
}
