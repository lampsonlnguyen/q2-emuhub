package main
import("context";"embed";"encoding/json";"fmt";"image";"image/color";"image/draw";_ "image/png";"io";"net/http";"os";"os/exec";"path/filepath";"regexp";"strings";"time";"log")
//go:embed assets/sprites/*.png sources.json
var assets embed.FS
var spriteCache = map[string]image.Image{}
type game struct {ID string `json:"id"`; Name string `json:"name"`; Repo string `json:"source"`; Icon string `json:"icon"`; Tag,Asset,SHA256 string `json:"-"`}
var idRE=regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,39}$")
var repoRE=regexp.MustCompile("^[A-Za-z0-9-]+/[A-Za-z0-9][A-Za-z0-9_.-]*$")
var partRE=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$")
var digestRE=regexp.MustCompile("^[a-f0-9]{64}$")
func config(root string)([]game,error){
 dir:=filepath.Join(root,"q2-emuhub");if e:=os.MkdirAll(filepath.Join(dir,"artwork"),0755);e!=nil{return nil,e}
 defaults,_:=assets.ReadFile("sources.json");p:=filepath.Join(dir,"sources.json")
 f,e:=os.OpenFile(p,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0644);if e==nil{_,e=f.Write(defaults);f.Close();if e!=nil{return nil,e}}else if !os.IsExist(e){return nil,e}
 f,e=os.Open(p);if e!=nil{return nil,e};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,65537));if e!=nil||len(b)>65536{return nil,fmt.Errorf("invalid source file")}
 var gs []game;if e=json.Unmarshal(b,&gs);e!=nil{return nil,e};if len(gs)==0||len(gs)>32{return nil,fmt.Errorf("invalid entry count")}
 seen:=map[string]bool{};for _,g:=range gs{if !idRE.MatchString(g.ID)||g.ID=="emuhub"||seen[g.ID]||len(g.Name)==0||len(g.Name)>80||g.Repo!=""&&!repoRE.MatchString(g.Repo)||!partRE.MatchString(g.Icon)||!strings.HasSuffix(g.Icon,".png"){return nil,fmt.Errorf("invalid source %q",g.ID)};seen[g.ID]=true};return gs,nil
}
func installed(root string,g game)bool{for _,n:=range []string{"q2app","q2-"+g.ID}{s,e:=os.Stat(filepath.Join(root,"."+g.ID,n));if e!=nil||!s.Mode().IsRegular(){return false}};return true}
func launch(root string,g game)error{dir:=filepath.Join(root,"."+g.ID);p:=filepath.Join(dir,"q2-"+g.ID);if !installed(root,g){return fmt.Errorf("not installed")};cmd:=exec.Command(p);cmd.Dir=dir;cmd.Stdout=os.Stdout;cmd.Stderr=os.Stderr;return cmd.Run()}
func discover(ctx context.Context,c *http.Client,g game)(game,error){
 if g.Repo==""{return g,fmt.Errorf("source not configured")}
 req,e:=http.NewRequestWithContext(ctx,"GET","https://api.github.com/repos/"+g.Repo+"/releases",nil);if e!=nil{return g,e};req.Header.Set("User-Agent","q2-emuhub");res,e:=c.Do(req);if e!=nil{return g,e};defer res.Body.Close();if res.StatusCode!=200{return g,fmt.Errorf("GitHub status %d",res.StatusCode)}
 var releases []struct{Tag string `json:"tag_name"`;Draft bool;Assets []struct{Name,Digest string}}
 if e=json.NewDecoder(io.LimitReader(res.Body,2<<20)).Decode(&releases);e!=nil{return g,e}
 for _,rel:=range releases{if rel.Draft||!partRE.MatchString(rel.Tag){continue};for _,a:=range rel.Assets{if a.Name!="q2-"+g.ID+".zip"&&a.Name!=g.ID+".zip"{continue};d:=strings.TrimPrefix(a.Digest,"sha256:");if !digestRE.MatchString(d){continue};g.Tag,g.Asset,g.SHA256=rel.Tag,a.Name,d;return g,nil}}
 return g,fmt.Errorf("no compatible ZIP with SHA256")
}
func sprite(root string,g game)image.Image{key:=root+"/"+g.ID+"/"+g.Icon;if im,ok:=spriteCache[key];ok{return im};for _,p:=range []string{filepath.Join(root,"q2-emuhub","artwork",g.Icon),"assets/sprites/"+g.Icon,"assets/sprites/"+g.ID+".png"}{var f io.ReadCloser;var e error;if strings.HasPrefix(p,"assets/"){f,e=assets.Open(p)}else{f,e=os.Open(p)};if e!=nil{continue};b,e:=io.ReadAll(io.LimitReader(f,512<<10));f.Close();if e!=nil{continue};cfg,_,e:=image.DecodeConfig(strings.NewReader(string(b)));if e!=nil||cfg.Width>512||cfg.Height>512||cfg.Width<1||cfg.Height<1{continue};im,_,e:=image.Decode(strings.NewReader(string(b)));if e==nil{if len(spriteCache)>=8{spriteCache=map[string]image.Image{}};spriteCache[key]=im;return im}};return image.NewRGBA(image.Rect(0,0,1,1))}
func paint(dst *image.RGBA,im image.Image,x,y,w,h int){b:=im.Bounds();if b.Dx()*h>b.Dy()*w{h=w*b.Dy()/b.Dx()}else{w=h*b.Dx()/b.Dy()};if w<1||h<1{return};for j:=0;j<h;j++{for i:=0;i<w;i++{c:=im.At(b.Min.X+i*b.Dx()/w,b.Min.Y+j*b.Dy()/h);draw.Draw(dst,image.Rect(x+i,y+j,x+i+1,y+j+1),image.NewUniform(c),image.Point{},draw.Over)}}}
func frame(root string,gs []game,idx,offset int)*image.RGBA{im:=image.NewRGBA(image.Rect(0,0,320,375));draw.Draw(im,im.Bounds(),image.NewUniform(color.RGBA{23,25,34,255}),image.Point{},draw.Src);for d:=-1;d<=1;d++{j:=(idx+d+len(gs))%len(gs);paint(im,sprite(root,gs[j]),60+d*240+offset,90,200,180)};for j:=range gs{c:=color.RGBA{85,90,105,255};if j==idx{c=color.RGBA{230,235,245,255}};draw.Draw(im,image.Rect(160-len(gs)*7+j*14,310,168-len(gs)*7+j*14,318),image.NewUniform(c),image.Point{},draw.Src)};label(im,gs[idx].Name,270);status:="AVAILABLE TO INSTALL";if installed(root,gs[idx]){status="INSTALLED"}else if gs[idx].Repo==""{status="COMING SOON"};label(im,status,290);return im}
func main(){root:=os.Getenv("Q2_CARD");if root==""{root="/mnt/mmc"};gs,e:=config(root);if e!=nil{log.Fatal(e)};if e=runUI(root,gs);e!=nil{log.Fatal(e)}}
func selectApp(root string,g game)error{if installed(root,g){return launch(root,g)};c,e:=newClient();if e!=nil{return e};ctx,cancel:=context.WithTimeout(context.Background(),5*time.Minute);defer cancel();g,e=discover(ctx,c,g);if e!=nil{return e};if e=install(ctx,c,root,g,func(p int){log.Printf("download %d%%",p)});e!=nil{return e};return recordVersion(root,g)}
