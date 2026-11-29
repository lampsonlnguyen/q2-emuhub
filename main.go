package main

import (
 "bufio"
 "context"
 _ "embed"
 "encoding/json"
 "fmt"
 "io"
 "log"
 "net"
 "net/http"
 "os"
 "os/signal"
 "path/filepath"
 "regexp"
 "strings"
 "sync"
 "syscall"
 "time"
)

//go:embed catalog.json
var catalogJSON []byte

type game struct {
 ID, Title, Repo, Tag, Asset, SHA256, IPG, Note string
 Needs []string
}

var safeID = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,39}$")
var safeRepo = regexp.MustCompile("^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$")
var safePart = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$")
var digestRE = regexp.MustCompile("^[a-f0-9]{64}$")

func loadCatalog() ([]game,error) {
 var games []game
 if err := json.Unmarshal(catalogJSON,&games); err != nil { return nil,err }
 seen := map[string]bool{}
 for _,g := range games {
  if !safeID.MatchString(g.ID) || !safeRepo.MatchString(g.Repo) || g.Title=="" || seen[g.ID] { return nil,fmt.Errorf("invalid catalog entry %q",g.ID) }
  seen[g.ID]=true
  if g.Tag!="" && (!safePart.MatchString(g.Tag)||!safePart.MatchString(g.Asset)||!strings.HasSuffix(g.Asset,".zip")||!digestRE.MatchString(g.SHA256)) {return nil,fmt.Errorf("invalid release: %s",g.ID)}
  for _,n:=range g.Needs {if !safeID.MatchString(n){return nil,fmt.Errorf("invalid dependency")}}
 }
 return games,nil
}

type app struct {
 root, state string
 games []game
 ctx context.Context
 client *http.Client
 mu sync.Mutex
 active string
 result map[string]string
 pct int
 wg sync.WaitGroup
}

func (a *app) installed(g game) bool {
 for _,name:=range []string{"q2app","q2-"+g.ID} {
  s,e:=os.Stat(filepath.Join(a.root,"."+g.ID,name));if e!=nil||!s.Mode().IsRegular(){return false}
 }
 return true
}

func (a *app) status(g game) string {
 if a.active==g.ID {return fmt.Sprintf("Downloading / installing %d%%",a.pct)}
 if a.installed(g){return "Installed"}
 if g.Tag=="" {return "In development"}
 if a.result[g.ID]!="" {return a.result[g.ID]}
 return "Available - "+g.Tag
}

func (a *app) start(g game) string {
 if a.active!="" {return "Another download is running"}
 if g.Tag=="" {return "No published game package"}
 if a.installed(g) {return "Already installed; use firmware App Store to update"}
 if _,e:=os.Lstat(filepath.Join(a.root,"."+g.ID));!os.IsNotExist(e){return "Existing folder; back it up before installing"}
 for _,n:=range g.Needs {if _,e:=os.Stat(filepath.Join(a.root,"."+n,"q2-"+n));e!=nil{return "Install "+n+" from the Q2 App Store first"}}
 if e:=os.WriteFile(a.state,[]byte("hold=1\n"),0600);e!=nil{return "Cannot keep device awake"}
 a.active=g.ID;a.pct=0;delete(a.result,g.ID)
 a.wg.Add(1)
 go func(){
  defer a.wg.Done()
  err:=install(a.ctx,a.client,a.root,g,func(p int){a.mu.Lock();a.pct=p;a.mu.Unlock()})
  a.mu.Lock();defer a.mu.Unlock()
  if err!=nil {log.Printf("install %s: %v",g.ID,err);a.result[g.ID]="Failed - retry"} else {a.result[g.ID]="Installed"}
  a.active=""
  _=os.Remove(a.state)
 }()
 return "Download started"
}

func esc(s string) string {return strings.NewReplacer("%","%25","\t","%09","\n","%0A","\r","%0D").Replace(s)}
func row(kind,uri,title,subtitle,context string) string {return strings.Join([]string{esc(kind),esc(uri),esc(title),esc(subtitle),esc(context),""},"\t")+"\n"}
func info(title,sub string) string{return row("info","",title,sub,"")}

func (a *app) reply(id,op,arg string) string {
 a.mu.Lock();defer a.mu.Unlock()
 status,msg,body:="ok","",""
 switch op {
 case "menu":
  msg="refresh"
  for _,g:=range a.games {body+=row("list","game",g.Title,a.status(g),g.ID)}
  body+=row("list","about","About","Install original game assets separately","")
 case "about":
  body+=info("Native Q2 game ports","No original iPod games are bundled.")
  body+=info("After installation","Copy your own IPG to the game folder.")
  body+=info("Library > Games","Return to Library to play.")
  body+=info("Updates","Use the firmware App Store or back up your files.")
 case "game","install":
  var found *game
  for i:=range a.games {if a.games[i].ID==arg{found=&a.games[i];break}}
  if found==nil {status,msg="error","Unknown game";break}
  g:=*found
  if op=="install"{msg=a.start(g);break}
  msg="refresh"
  body+=info(g.Title,g.Note)
  body+=info("Status",a.status(g))
  if g.Tag!="" {body+=info("GitHub release",g.Repo+" / "+g.Tag)}
  if g.IPG!="" {body+=info("Original assets needed",g.IPG);body+=info("Copy IPG to","."+g.ID+"/ on SD card")}
  for _,n:=range g.Needs{body+=info("Dependency",n+" - firmware App Store")}
  if g.Tag!=""&&!a.installed(g)&&a.active=="" {body+=row("action","install","Download and install",g.Tag,g.ID)}
  if a.installed(g){body+=info("Open Library > Games","Exit this catalog first")}
 default:
  status,msg="error","Unknown request"
 }
 return "Q2SPOT/1\n"+esc(id)+"\t"+status+"\t"+esc(msg)+"\t\n"+body
}

func (a *app) serve(c net.Conn) {
 defer c.Close()
 _=c.SetDeadline(time.Now().Add(3*time.Second))
 r:=bufio.NewReader(io.LimitReader(c,8192))
 header,e:=r.ReadString('\n');if e!=nil||header!="Q2SPOT/1\n"{return}
 line,e:=r.ReadString('\n');if e!=nil{return}
 fields:=strings.Split(strings.TrimSuffix(line,"\n"),"\t")
 if len(fields)<2||len(fields)>3||len(fields[0])>20{return}
 for _,ch:=range fields[0]{if ch<'0'||ch>'9'{return}}
 if fields[0]==""{return}
 arg:="";if len(fields)==3{arg=fields[2]}
 // All supported operation names and IDs are unescaped ASCII tokens.
 _,_=io.WriteString(c,a.reply(fields[0],fields[1],arg))
}

func main(){
 games,e:=loadCatalog();if e!=nil{log.Fatal(e)}
 root:=os.Getenv("Q2_CARD");if root==""{root="/mnt/mmc"}
 ctx,cancel:=signal.NotifyContext(context.Background(),syscall.SIGTERM,syscall.SIGINT);defer cancel()
 client,e:=newClient();if e!=nil{log.Fatal(e)}
 a:=&app{root:root,state:"/tmp/q2-ipodgames.state",games:games,ctx:ctx,client:client,result:map[string]string{}}
 socket:="/tmp/q2-ipodgames.browse.sock"
 _=os.Remove(socket)
 l,e:=net.Listen("unix",socket);if e!=nil{log.Fatal(e)}
 defer l.Close();defer os.Remove(socket);defer os.Remove(a.state)
 a.wg.Add(1)
 go func(){defer a.wg.Done();a.loadIcons()}()
 go func(){<-ctx.Done();l.Close()}()
 for {c,e:=l.Accept();if e!=nil{break};a.serve(c)}
 cancel();a.wg.Wait()
}
