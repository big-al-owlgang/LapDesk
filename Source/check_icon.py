"""Read the built Windows PE and compare its embedded icon with Lapdesk.ico."""
from pathlib import Path
from struct import unpack_from
import sys
exe=Path(sys.argv[1]).read_bytes()
icon=Path(__file__).with_name('Lapdesk.ico').read_bytes()
def read(fmt,offset,buf=exe):
    return unpack_from('<'+fmt,buf,offset)
pe,=read('I',60)
assert exe[:2]==b'MZ' and exe[pe:pe+4]==b'PE\x00\x00'
machine,n=read('HH',pe+4)
assert machine==0x8664 and read('H',pe+24)==(0x20b,)
assert read('H',pe+24+68)==(2,)  # Windows GUI
header=pe+24+read('H',pe+20)[0]
root=read('I',pe+24+112+16)[0]
for i in range(n):
    name,memsize,base,storedsize,filepos=read('8sIIII',header+40*i)
    if name.rstrip(b'\x00')==b'.rsrc':
        assert root==base
        break
else: raise ValueError('Missing resource directory')
def directory(offset):
    pos=filepos+offset
    named,ids=read('HH',pos+12)
    assert not named
    return dict(read('II',pos+16+8*i) for i in range(ids))
def children(entry):
    assert entry&0x80000000
    return directory(entry&0x7fffffff)
def resource(entry):
    loc,=children(entry).values()
    addr,size=read('II',filepos+loc)
    assert base<=addr and addr+size<=base+storedsize
    return exe[filepos+addr-base:filepos+addr-base+size]
types=directory(0)
groups=children(types[14])
assert set(groups)=={1}
group=resource(groups[1])
images=children(types[3])
reserved,kind,count=read('HHH',0,icon)
assert (reserved,kind,count)==(0,1,16) and group[:6]==icon[:6]
sizes=[]
for i in range(count):
    p,q=6+i*16,6+i*14
    assert icon[p:p+12]==group[q:q+12]
    rid,=read('H',q+12,group)
    w,h,colors,zero,planes,bits,length,at=read('BBBBHHII',p,icon)
    assert w==h and bits==32 and planes==1
    n=w or 256
    payload=resource(images[rid])
    assert payload==icon[at:at+length]
    if n<=64:
        assert read('IiiHH',0,payload)==(40,n,2*n,1,32)
        assert payload[43]==0 and payload[43+4*(n*n//2+n//3)]==255
    else:
        assert payload.startswith(b'\x89PNG') and unpack_from('>II',payload,16)==(n,n)
    sizes.append(n)
assert sizes==[16,20,24,28,32,36,40,48,56,60,64,72,80,96,128,256]
print('Verified Windows x64 GUI, group 1 and all 16 embedded icons:',sizes)
