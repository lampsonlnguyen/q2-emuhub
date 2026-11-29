package main
import("bytes";"image";"image/png";"image/jpeg";"testing")
func TestIcon(t *testing.T){
 var b bytes.Buffer
 if e:=png.Encode(&b,image.NewRGBA(image.Rect(0,0,52,40)));e!=nil{t.Fatal(e)}
 out,e:=iconJPEG(b.Bytes());if e!=nil{t.Fatal(e)}
 c,e:=jpeg.DecodeConfig(bytes.NewReader(out));if e!=nil||c.Width!=64||c.Height!=64{t.Fatal(c,e)}
 if _,e=iconJPEG([]byte("bad"));e==nil{t.Fatal("accepted invalid icon")}
 if artKey("zuma")==artKey("pego"){t.Fatal("key collision")}
}
