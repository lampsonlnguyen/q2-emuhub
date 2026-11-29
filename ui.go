package main
import("encoding/binary";"fmt";"image";"os";"path/filepath";"syscall";"time";"unsafe";"sync")
func ioctl(fd uintptr,req uintptr,p unsafe.Pointer)error{_,_,e:=syscall.Syscall(syscall.SYS_IOCTL,fd,req,uintptr(p));if e!=0{return e};return nil}
func runUI(root string,gs []game)error{
 f,e:=os.OpenFile("/dev/fb0",os.O_RDWR,0);if e!=nil{return e};defer f.Close()
 var v [160]byte;var fix [80]byte;if e=ioctl(f.Fd(),0x4600,unsafe.Pointer(&v[0]));e!=nil{return e};if e=ioctl(f.Fd(),0x4602,unsafe.Pointer(&fix[0]));e!=nil{return e}
 u:=func(i int)int{return int(binary.LittleEndian.Uint32(v[i:]))};w,h,bpp:=u(0),u(4),u(24);stride:=int(binary.LittleEndian.Uint32(fix[44:]));if w!=320||h!=375||(bpp!=16&&bpp!=32)||stride<w*bpp/8||stride>8192||u(16)!=0||u(20)!=0{return fmt.Errorf("unsupported framebuffer %dx%d %d stride %d",w,h,bpp,stride)}
 mem,e:=syscall.Mmap(int(f.Fd()),0,stride*h,syscall.PROT_READ|syscall.PROT_WRITE,syscall.MAP_SHARED);if e!=nil{return e};defer syscall.Munmap(mem)
 show:=func(im *image.RGBA){for y:=0;y<h;y++{for x:=0;x<w;x++{c:=im.RGBAAt(x,y);value:=uint32(0);for i,ch:=range []uint8{c.R,c.G,c.B,255}{off,n:=u(32+i*12),u(36+i*12);if n>0&&n<=8&&off+n<=bpp{value|=uint32(ch>>(8-n))<<off}};p:=y*stride+x*bpp/8;if bpp==16{binary.LittleEndian.PutUint16(mem[p:],uint16(value))}else{binary.LittleEndian.PutUint32(mem[p:],value)}}}}
 events:=make(chan int,32);done:=make(chan struct{});var files []*os.File;var wg sync.WaitGroup
 paths,_:=filepath.Glob("/dev/input/event*");for _,p:=range paths{in,e:=os.Open(p);if e!=nil{continue};files=append(files,in);wg.Add(1);go func(in *os.File){defer wg.Done();var b [16]byte;for{n,e:=in.Read(b[:]);if e!=nil{return};if n!=16{continue};typ,code,val:=binary.LittleEndian.Uint16(b[8:]),binary.LittleEndian.Uint16(b[10:]),int32(binary.LittleEndian.Uint32(b[12:]));k:=0;if typ==1&&val==1{switch code{case 105,165:k=-1;case 106,163:k=1;case 28,352:k=2;case 1,158:k=3}};if typ==2&&(code==7||code==8)&&val!=0{if val>0{k=1}else{k=-1}};if k!=0{select{case events<-k:case <-done:return}}}}(in)}
 defer func(){close(done);for _,f:=range files{f.Close()}}();if len(files)==0{return fmt.Errorf("no input devices")}
 idx:=0;show(frame(root,gs,idx,0));for k:=range events{switch k{case 3:return nil;case 2:if e:=selectApp(root,gs[idx]);e!=nil{fmt.Fprintln(os.Stderr,e)};show(frame(root,gs,idx,0));case -1,1:idx=(idx+k+len(gs))%len(gs);for n:=4;n>=0;n--{show(frame(root,gs,idx,k*n*48));time.Sleep(15*time.Millisecond)}}};return nil
}
