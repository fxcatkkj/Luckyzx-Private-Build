#!/usr/bin/env python3
"""Generate Windows x64 resources from the panel logo. Requires Python 3 and Pillow."""
from pathlib import Path
import io
import re
import struct
import xml.etree.ElementTree as ET
from PIL import Image, ImageDraw
ROOT=Path(__file__).resolve().parents[1]
def pad(b,n=4):return b+b'\0'*((-len(b))%n)
def wide(s):return (s+'\0').encode('utf-16le')
def block(key,value=b'',children=b'',text=False):
 head=pad(struct.pack('<HHH',0,len(value)//2 if text else len(value),int(text))+wide(key))
 b=head+pad(value)+children
 return struct.pack('<H',len(b))+b[2:]
logo = ET.parse(ROOT / 'web/logo.svg').getroot()
x0, y0, width, height = map(float, logo.attrib['viewBox'].split())
if x0 or y0 or width != height:
    raise ValueError('Expected a square logo viewBox starting at 0,0')


def icon_png(size):
    scale = size * 4 / width
    image = Image.new('RGBA', (size * 4, size * 4))
    draw = ImageDraw.Draw(image)
    for element in logo:
        attrs = element.attrib
        if element.tag.endswith('}rect'):
            x, y = (float(attrs.get(axis, 0)) for axis in ('x', 'y'))
            box = (x, y, x + float(attrs['width']), y + float(attrs['height']))
            draw.rounded_rectangle(tuple(value * scale for value in box),
                                   radius=float(attrs['rx']) * scale, fill=attrs['fill'])
        elif element.tag.endswith('}polygon'):
            points = [tuple(float(value) * scale for value in pair.split(','))
                      for pair in attrs['points'].split()]
            draw.polygon(points, fill=attrs['fill'])
        else:
            raise ValueError(f'Unsupported logo element: {element.tag}')
    buffer = io.BytesIO()
    image.resize((size, size), Image.Resampling.LANCZOS).save(buffer, format='PNG')
    return buffer.getvalue()


icons = [(size, icon_png(size)) for size in (16, 24, 32, 48, 64, 128, 256)]
group = struct.pack('<HHH', 0, 1, len(icons))
for resource_id, (size, png) in enumerate(icons, 1):
    group += struct.pack('<BBBBHHIH', size % 256, size % 256, 0, 0, 1, 32, len(png), resource_id)

release = re.search(r'^const Version = "([0-9]+\.[0-9]+\.[0-9]+)"$', (ROOT / 'model.go').read_text(encoding='utf-8'), re.M)[1]
major, minor, patch = map(int, release.split('.'))
manifest=b'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?><assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0"><assemblyIdentity version="3.0.0.0" processorArchitecture="amd64" name="Luckyzx.Launcher" type="win32"/><description>Luckyzx Private Build</description><trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo><compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility><application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings><dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness><longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware></windowsSettings></application></assembly>'''
manifest = manifest.replace(b'version="3.0.0.0"', f'version="{release}.0"'.encode('ascii'))
version_words = (major << 16 | minor, patch << 16)
fixed = struct.pack('<13I', 0xfeef04bd, 0x10000, *version_words, *version_words, 0x3f, 0, 0x40004, 1, 0, 0, 0)
strings={'CompanyName':'Luckyzx','FileDescription':'Luckyzx Private Build','FileVersion':release,'InternalName':'Luckyzx Launcher','OriginalFilename':'Luckyzx Launcher.exe','ProductName':'Luckyzx Private Build','ProductVersion':release,'LegalCopyright':'Luckyzx integration · GPL-3.0'}
values=b''.join(pad(block(k,wide(v),text=True)) for k,v in strings.items())
version=block('VS_VERSION_INFO',fixed,pad(block('StringFileInfo',children=block('040904b0',children=values,text=True),text=True))+block('VarFileInfo',children=block('Translation',struct.pack('<HH',0x409,1200)),text=True))
# Use the same seven images for the launched game window and the Explorer icon.
media = ROOT / 'web/media'
media.mkdir(exist_ok=True)
directory = bytearray(struct.pack('<HHH', 0, 1, len(icons)))
offset = 6 + 16 * len(icons)
for size, png in icons:
    directory.extend(struct.pack('<BBBBHHII', size % 256, size % 256, 0, 0, 1, 32, len(png), offset))
    offset += len(png)
(media / 'lucky.ico').write_bytes(directory + b''.join(png for _, png in icons))
game_strings = dict(strings, FileDescription='Luckyzx Build', ProductName='Luckyzx Build',
                    InternalName='Luckyzx Build', OriginalFilename='Luckyzx Build.exe')
game_values = b''.join(pad(block(k,wide(v),text=True)) for k,v in game_strings.items())
game_version = block('VS_VERSION_INFO',fixed,pad(block('StringFileInfo',children=block('040904b0',children=game_values,text=True),text=True))+block('VarFileInfo',children=block('Translation',struct.pack('<HH',0x409,1200)),text=True))
resources={10:{100:game_version},3:{i+1:b for i,(_,b) in enumerate(icons)},14:{1:group},16:{1:version},24:{1:manifest}}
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
