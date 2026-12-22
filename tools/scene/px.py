"""Tiny pixel-art engine: every pixel is (ramp, level); a light pass then moves
levels along hue-shifted ramps, so the whole scene shares 48 colours."""
import numpy as np
RAMPS=dict(
n='12121b 171823 1d1f2e 24283b 2e334c 3b4262 525b85 7a84b0',
w='17131c 231a26 35242f 523240 7d4a45 b5764f e0af68 ffdd95',
m='15121f 1f182d 2e2142 452e60 684488 9568c0 bb9af7 e4d2ff',
c='10141f 15202f 1b3044 244a62 33708c 4fa3c4 7dcfff cdf1ff',
r='180f18 2a1521 431c2c 6d293c a34054 d95f78 f7768e ffb3bd',
g='0f1519 152024 1d3030 2a4638 43683f 6d9650 9ece6a d0ee9f')
K='nwmcrg'
PAL=np.array([[int(h[i:i+2],16) for i in(0,2,4)] for k in K for h in RAMPS[k].split()],np.uint8)
B4=np.array([[0,8,2,10],[12,4,14,6],[3,11,1,9],[15,7,13,5]])/16-.47
class C:
    def __init__(s,w,h):
        s.w,s.h=w,h; s.hue=np.zeros((h,w),int); s.lv=np.zeros((h,w)); s.lit=np.zeros((h,w),bool); s.lights=[]
    def p(s,x,y,c):
        """c: 'n3' lit surface, 'w6!' glows by itself."""
        if 0<=x<s.w and 0<=y<s.h:
            s.hue[y,x]=K.index(c[0]); s.lv[y,x]=int(c[1]); s.lit[y,x]=c[-1]!='!'
    def r(s,x,y,w,h,c):
        x0,y0,x1,y1=max(x,0),max(y,0),min(x+w,s.w),min(y+h,s.h)
        if x1>x0 and y1>y0:
            s.hue[y0:y1,x0:x1]=K.index(c[0]); s.lv[y0:y1,x0:x1]=int(c[1]); s.lit[y0:y1,x0:x1]=c[-1]!='!'
    def box(s,x,y,w,h,f,hi=None,lo=None):
        s.r(x,y,w,h,f)
        if hi: s.r(x,y,w,1,hi); s.r(x,y,1,h,hi)
        if lo: s.r(x,y+h-1,w,1,lo); s.r(x+w-1,y,1,h,lo)
    def line(s,x0,y0,x1,y1,c):
        n=max(abs(x1-x0),abs(y1-y0),1)
        for i in range(n+1): s.p(round(x0+(x1-x0)*i/n),round(y0+(y1-y0)*i/n),c)
    def wire(s,x0,y0,x1,y1,sag,c):
        px=py=None
        for x in range(x0,x1+1):
            t=(x-x0)/(x1-x0); y=round(y0+(y1-y0)*t+sag*4*t*(1-t))
            if py is not None and abs(y-py)>1:
                for yy in range(min(y,py)+1,max(y,py)): s.p(x,yy,c)
            s.p(x,y,c); py=y
    def spr(s,x,y,rows,key,sc=1):
        for j,row in enumerate(rows.strip('\n').split('\n')):
            for i,ch in enumerate(row):
                if ch in key: s.r(x+i*sc,y+j*sc,sc,sc,key[ch])
    def shade(s,x,y,w,h,d):
        x0,y0,x1,y1=max(x,0),max(y,0),min(x+w,s.w),min(y+h,s.h)
        s.lv[y0:y1,x0:x1]=np.clip(s.lv[y0:y1,x0:x1]+d,0,7)
    def light(s,x,y,hue,rad,pw,sy=1.0,mask=None): s.lights.append((x,y,K.index(hue),rad,pw,sy,mask))
    def render(s):
        yy,xx=np.mgrid[0:s.h,0:s.w]; add=np.zeros((6,s.h,s.w))
        for x,y,h,rad,pw,sy,mask in s.lights:
            d=np.sqrt((xx-x)**2+((yy-y)*sy)**2)/rad; v=pw*np.clip(1-d,0,1)**1.5
            if mask: v=v*((xx>=mask[0])&(xx<mask[2])&(yy>=mask[1])&(yy<mask[3]))
            add[h]=np.maximum(add[h],v)
        tot=add.max(0)
        dith=np.tile(B4,(s.h//4+1,s.w//4+1))[:s.h,:s.w]*.62
        # hues meet in a dithered seam, not a hard edge
        dom=(add+np.stack([np.roll(dith,k*3,(0,1)) for k in range(6)])*.55*(add>.05)).argmax(0)
        # light reaches dark materials less, so outlines and gaps stay dark
        gain=np.clip(.35+s.lv*.28,.35,1.2)
        lv=np.where(s.lit,np.maximum(np.clip(np.floor(s.lv+tot*gain+.5+np.where(tot>.15,dith,0)),0,5),np.minimum(s.lv,7)),s.lv).astype(int)
        hue=np.where(s.lit&(s.hue==0)&(tot*gain+dith*.5>.5),dom,s.hue)
        return hue*8+lv
