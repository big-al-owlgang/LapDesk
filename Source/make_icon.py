"""Compile the in-app SVG into an ICO for Windows and a mark for the timer.
Requires Playwright and Chromium only if the original artwork changes.
"""
import base64
import os
from pathlib import Path
import re
from struct import pack
from playwright.sync_api import sync_playwright

here=Path(__file__).resolve().parent
svg=re.search(r'<svg\b.*?</svg>',(here/'app.html').read_text(encoding='utf-8'),re.S).group()
sizes=[16,20,24,28,32,36,40,48,56,60,64,72,80,96,128,256]
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.environ.get('CHROMIUM','/usr/bin/chromium'))
    frames=browser.new_page().evaluate('''async ([svg, sizes])=>{
        const mark=new DOMParser().parseFromString(svg,"text/html").querySelector("svg")
        mark.setAttribute("width","1024")
        mark.setAttribute("height","1024")
        const logo=new Image()
        logo.src="data:image/svg+xml;charset=utf-8,"+encodeURIComponent(new XMLSerializer().serializeToString(mark))
        await logo.decode()
        return sizes.map(n=>{
            const c=document.createElement("canvas")
            c.width=c.height=n
            const ctx=c.getContext("2d")
            ctx.imageSmoothingEnabled=true
            ctx.imageSmoothingQuality="high"
            ctx.drawImage(logo,0,0,n,n)
            if(n>64)return c.toDataURL("image/png").split(",")[1]
            // Standard 32-bit bottom-up Windows icon bitmap with its AND mask.
            const rgba=ctx.getImageData(0,0,n,n).data
            const stride=4*Math.ceil(n/32), pixels=new Uint8Array(n*(n*4+stride))
            for(let y=0;y<n;y++)for(let x=0;x<n;x++){
                const src=4*((n-1-y)*n+x), to=4*(y*n+x)
                pixels.set([rgba[src+2],rgba[src+1],rgba[src],rgba[src+3]],to)
                if(!rgba[src+3])pixels[4*n*n+y*stride+(x>>3)]|=128>>(x%8)
            }
            return btoa(String.fromCharCode(...pixels))
        })
    }''',[svg,sizes])
    browser.close()
directory=pack('<HHH',0,1,len(sizes))
data=bytearray()
for n,frame in zip(sizes,frames):
    body=base64.b64decode(frame)
    if n<=64:
        body=pack('<IiiHHIIiiII',40,n,n*2,1,32,0,n*n*4,0,0,0,0)+body
    if n==256:
        (here/'clock.png').write_bytes(body)
    directory+=pack('<BBBBHHII',n%256,n%256,0,0,1,32,len(body),6+16*len(sizes)+len(data))
    data.extend(body)
(here/'Lapdesk.ico').write_bytes(directory+data)
