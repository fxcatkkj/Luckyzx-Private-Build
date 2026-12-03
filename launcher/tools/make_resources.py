#!/usr/bin/env python3
"""Regenerate Windows icon/manifest/version COFF. Optional: Python 3 + Pillow.
The checked-in .syso is sufficient for normal Go builds. No resource compiler needed.
"""
from pathlib import Path
import struct, io
from PIL import Image, ImageDraw
ROOT=Path(__file__).resolve().parents[1]
def pad(b,n=4):return b+b'\0'*((-len(b))%n)
def wide(s):return (s+'\0').encode('utf-16le')
def block(key,value=b'',children=b'',text=False):
 head=pad(struct.pack('<HHH',0,len(value)//2 if text else len(value),int(text))+wide(key))
 b=head+pad(value)+children
 return struct.pack('<H',len(b))+b[2:]
icons=[]
for size in (48,256):
 scale=4;im=Image.new('RGBA',(size*scale,size*scale));d=ImageDraw.Draw(im)
 def rect(box,r,fill):d.rounded_rectangle(tuple(round(v*size*scale/64) for v in box),radius=r*size*scale/64,fill=fill)
 rect((0,0,64,64),18,'#c7b4ff')
 def poly(points):d.polygon([(round(x*size*scale/64),round(y*size*scale/64)) for x,y in points],fill="#1e1640")
 poly([(17,16),(24,16),(24,40),(36,40),(30,47),(17,47)])
 poly([(33,17),(49,17),(39,28),(49,28),(33,47),(25,47),(38,32),(29,32),(38,23),(29,23)])
 im=im.resize((size,size),Image.Resampling.LANCZOS);f=io.BytesIO();im.save(f,format='PNG');icons.append((size,f.getvalue()))
ico=struct.pack('<HHH',0,1,len(icons));offset=6+16*len(icons);group=ico
for i,(size,b) in enumerate(icons):
 fields=struct.pack('<BBBBHHI',size%256,size%256,0,0,1,32,len(b));ico+=fields+struct.pack('<I',offset);group+=fields+struct.pack('<H',i+1);offset+=len(b)
ico+=b''.join(b for _,b in icons);(ROOT/'web/logo.ico').write_bytes(ico)
manifest=b'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?><assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0"><assemblyIdentity version="3.0.0.0" processorArchitecture="amd64" name="Luckyzx.Launcher" type="win32"/><description>Luckyzx Private Build</description><trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo><compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility><application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings><dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness><longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware></windowsSettings></application></assembly>'''
fixed=struct.pack('<13I',0xfeef04bd,0x10000,0x30000,0,0x30000,0,0x3f,0,0x40004,1,0,0,0)
strings={'CompanyName':'Luckyzx','FileDescription':'Luckyzx Private Build','FileVersion':'3.0.0','InternalName':'Luckyzx Launcher','OriginalFilename':'Luckyzx Launcher.exe','ProductName':'Luckyzx Launcher','ProductVersion':'3.0.0','LegalCopyright':'Luckyzx integration · GPL-3.0'}
values=b''.join(pad(block(k,wide(v),text=True)) for k,v in strings.items())
version=block('VS_VERSION_INFO',fixed,pad(block('StringFileInfo',children=block('040904b0',children=values,text=True),text=True))+block('VarFileInfo',children=block('Translation',struct.pack('<HH',0x409,1200)),text=True))
resources={3:{i+1:b for i,(_,b) in enumerate(icons)},14:{1:group},16:{1:version},24:{1:manifest}}
data=bytearray();relocs=[]
def reserve(n):off=len(data);data.extend(b'\0'*n);return off
def directory(items):
 off=reserve(16+8*len(items));struct.pack_into('<IIHHHH',data,off,0,0,0,0,0,len(items));return off
root=directory(resources);leaves=[]
for ti,(kind,entries) in enumerate(sorted(resources.items())):
 sub=directory(entries);struct.pack_into('<II',data,root+16+ti*8,kind,sub|0x80000000)
 for ni,(rid,payload) in enumerate(sorted(entries.items())):
  lang=directory([1]);struct.pack_into('<II',data,sub+16+ni*8,rid,lang|0x80000000)
  ent=reserve(16);struct.pack_into('<II',data,lang+16,0x409,ent);leaves.append((ent,payload))
for ent,payload in leaves:
 data.extend(b'\0'*((-len(data))%4));offset=len(data);data.extend(payload);struct.pack_into('<IIII',data,ent,offset,len(payload),0,0);relocs.append(struct.pack('<IIH',ent,0,3))
raw=bytes(data);rel=b''.join(relocs);ptr=60+len(raw)+len(rel)
header=struct.pack('<HHIIIHH',0x8664,1,0,ptr,1,0,0)
section=struct.pack('<8sIIIIIIHHI',b'.rsrc\0\0\0',0,0,len(raw),60,60+len(raw),0,len(relocs),0,0x40000040)
symbol=struct.pack('<8sIhHBB',b'.rsrc\0\0\0',0,1,0,3,0)
(ROOT/'resources_windows_amd64.syso').write_bytes(header+section+raw+rel+symbol+struct.pack('<I',4))
print('Generated icon, manifest and version resources')
