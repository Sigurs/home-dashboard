"""A back street in Tokyo after rain. Every object is placed by hand."""
import sys
from px import *
from PIL import Image
W,H,G=880,300,258            # G: where walls meet the pavement
c=C(W,H)
# ---------- glyphs
F={'ra':".#####./......./#######/......#/.....#./....#../..##...",'bar':"...#.../...#.../...#.../...#.../...#.../...#.../...#...",
'-':"......./......./......./#######/......./......./.......",'me':".....#./.....#./.#..#../..##.../..##.../.#..#../#......",
'n':"##...../......#/......#/.....#./....#../..##.../##.....",'ka':"..#..../..#..../#######/..#...#/..#...#/.#....#/#...##.",
'o':"....#../#######/....#../...##../..#.#../.#..#../#..##..",'ke':".#...../.#...../.######/#...#../....#../...#.../..#....",
'hon':"...#.../...#.../#######/..###../.#.#.#./#..#..#/.#####./...#...",'yu':"...#.../#.####./##.#..#/#..#..#/#..#..#/#..###./...#.../..#....",'ko':"#######/......#/......#/......#/......#/......#/#######",'i':".....##/...##../###.#../....#../....#../....#../....#..",
'sake':"#.#######/.#..#.#../#.#######/.##.#.#.#/..##.##.#/.#.#...##/#..#####./#..#...#./#..#####.",
'ho':"...#.../...#.../#######/...#.../.#.#.#./#..#..#/..##...",'te':".#####./......./#######/...#.../...#.../..#..../.#.....",'ru':"..#.#../..#.#../..#.#../..#.#../..#.#.#/.#..##./#...#..",
'2':"##./..#/.#./#../###",'4':"#.#/#.#/###/..#/..#",'H':"#.#/#.#/###/#.#/#.#",'B':"##./#.#/##./#.#/##.",'A':".#./#.#/###/#.#/#.#",'R':"##./#.#/##./#.#/#.#",'P':"##./#.#/##./#../#.."}
def g(n,x,y,col): 
    for j,r in enumerate(F[n].split('/')):
        for i,ch in enumerate(r):
            if ch=='#': c.p(x+i,y+j,col)
def word(s,x,y,col):
    for ch in s: g(ch,x,y,col); x+=4
# ---------- sky: flat top colour, then dithered bands down to the city glow
def sky():
    stops=[(0,'n0'),(70,'n1'),(118,'n2'),(150,'m1'),(176,'m2'),(200,'m3')]
    for y in range(H):
        a=[s for s in stops if s[0]<=y][-1]; nx=[s for s in stops if s[0]>y]
        for x in range(W):
            col=a[1]
            if nx:
                t=(y-a[0])/(nx[0][0]-a[0])
                if t>.55 and (t-.55)/.45*.9>B4[y%4,x%4]+.47: col=nx[0][1]
            c.p(x,y,col+'!')
    for x,y,b in [(30,60,0),(66,96,1),(101,38,0),(152,72,0),(171,110,0),(188,140,1),(206,100,0),(228,58,1),(262,120,0),(291,86,0),(301,146,0),(338,40,0),(361,98,1),(402,66,0),(447,30,0),(470,104,0),(512,84,1),(556,52,0),(598,98,0),(633,40,0),(661,82,1),(706,58,0),(742,100,0),(790,36,0),(822,78,1),(858,56,0)]:
        c.p(x,y,'n6!')
        if b:
            for dx,dy in((1,0),(-1,0),(0,1),(0,-1)): c.p(x+dx,y+dy,'n4!')
def cloud(x,y,rows,col,edge):
    for j,(o,w) in enumerate(rows):
        c.r(x+o,y+j,w,1,col+'!')
        c.r(x+o,y+j,max(2,w//9),1,edge+'!')
def clouds():
    cloud(268,150,[(20,24),(12,46),(4,70),(0,92),(9,60)],'m2','m3')
    cloud(60,132,[(26,18),(10,52),(0,84),(14,50)],'n3','n4')
    cloud(520,128,[(30,26),(16,58),(0,104),(22,60)],'n3','n4')
    cloud(700,150,[(18,30),(6,66),(0,88),(20,40)],'m2','m3')
def moon(x,y):
    rows="""
....####....
..########..
.##########.
.####oo####.
###oooo#####
###ooo###o##
#########o##
########oo##
.####o#####.
.##########.
..########..
....####....
"""
    c.spr(x,y,rows,{'#':'n7!','o':'n6!'})
# ---------- distance
def far():
    # hazy towers: (x, top, width, crown)
    for x,t,w,k in [(0,176,22,0),(20,164,16,1),(40,182,30,0),(74,170,14,2),(92,178,24,0),(120,160,20,1),(146,174,26,0),(176,182,18,0),(198,172,14,2),(216,180,20,0),(276,176,18,1),(298,184,24,0),(326,168,16,0),(346,178,26,2),(376,164,18,1),(398,180,26,0),(428,170,20,0),(452,158,16,2),(472,176,28,0),(504,166,22,1),(530,180,24,0),(558,170,18,0),(580,178,28,2),(612,160,20,1),(636,176,24,0),(664,168,16,0),(684,180,30,1),(718,162,18,2),(740,176,26,0),(770,170,20,0),(794,180,24,1),(822,164,18,0),(844,178,36,2)]:
        c.r(x,t,w,90,'n2!'); c.r(x,t,1,90,'n3!')
        if k==1: c.r(x+3,t-4,w-6,4,'n2!'); c.r(x+w//2,t-11,1,7,'n2!'); c.p(x+w//2,t-12,'r5!')
        if k==2: c.r(x+2,t-2,5,2,'n2!'); c.r(x+w-4,t-6,1,6,'n2!')
        for j in range(t+4,t+34,4):
            for i in range(x+3,x+w-2,3):
                if (i*7+j*13+x)%11 in(0,4): c.p(i,j,('m4!','n5!','w4!')[(i+j)%3])
def tower(x,b):
    """lattice tower, 64 px, lit from inside"""
    prof=lambda y:1+((y/64)**2.3)*13
    for y in range(64):
        h=prof(y); yy=b-64+y
        L,R=round(x-h),round(x+h)
        c.p(L,yy,'w5!'); c.p(R,yy,'w5!'); 
        if h>2.2:
            c.p(L+1,yy,'w4!'); c.p(R-1,yy,'w3!')
            k=y%8; span=R-L-2
            c.p(L+1+round(span*k/7),yy,'w4!'); c.p(R-1-round(span*k/7),yy,'w3!')
            if y%8==0: c.r(L,yy,R-L+1,1,'w5!')
    for y in range(b-13,b):       # arch between the legs
        q=round((1-((b-y)/13)**2)**.5*8)
        c.r(x-q,y,2*q+1,1,'m2!')
    for y,w in((b-25,17),(b-24,17),(b-23,15),(b-44,7),(b-43,7)): c.r(x-w//2,y,w,1,'w6!' if y%2 else 'w3!')
    c.r(x,b-76,1,13,'r4!'); c.r(x,b-70,1,2,'w5!'); c.p(x,b-77,'r7!'); c.p(x-1,b-76,'r5!'); c.p(x+1,b-76,'r5!')
def viaduct(y):
    """railway behind the houses, with a train passing"""
    c.r(0,y,W,3,'n4!'); c.r(0,y+3,W,2,'n3!'); c.r(0,y+5,W,60,'n1!')
    for x in range(8,W,34): c.r(x,y+5,6,60,'n2!'); c.r(x,y+5,1,60,'n3!'); c.r(x+6,y+5,2,1,'n2!'); c.r(x-2,y+5,2,1,'n2!')
    for x in range(20,W,68): c.r(x,y-20,1,20,'n4!'); c.r(x,y-19,9,1,'n4!'); c.p(x+7,y-18,'n5!')
    c.r(0,y-17,W,1,'n3!')
    for x in range(0,W,4): c.p(x,y-1,'n4!')
def train(x,y):
    for k in range(3):
        X=x+k*74
        c.r(X,y-13,72,12,'n5!'); c.r(X+1,y-14,70,1,'n6!'); c.r(X,y-5,72,2,'g5!'); c.r(X,y-2,72,1,'n3!')
        for i in range(4,68,8):
            if (i-4)%24==16: c.r(X+i,y-12,6,10,'n4!'); c.r(X+i+1,y-11,1,5,'w6!'); c.r(X+i+4,y-11,1,5,'w6!'); c.r(X+i,y-5,6,2,'g4!')
            else: c.r(X+i,y-11,7,5,'w6!'); c.r(X+i,y-11,7,1,'w7!'); 
        for i,s in((9,1),(30,0),(34,1),(55,0),(60,1)): c.r(X+i,y-9,2,3,'n1!'); c.p(X+i,y-10,'n1!') if s else None
        c.r(X+10,y-1,8,1,'n1!'); c.r(X+52,y-1,8,1,'n1!'); c.r(X+30,y-16,9,2,'n4!')
        if k<2: c.r(X+72,y-11,2,9,'n1!')
    c.r(x+3*74-2,y-12,1,9,'n6!'); c.p(x+3*74-2,y-4,'w7!'); c.p(x+3*74-2,y-5,'w7!')
# ---------- building parts
def bricks(x,y,w,h,a,b,cw=6,ch=3):
    for j in range(0,h):
        for i in range(0,w):
            r=j//ch
            if j%ch==ch-1 or (i+(r%2)*(cw//2))%cw==cw-1: c.p(x+i,y+j,b)
            else: c.p(x+i,y+j,a)
def tiles(x,y,w,h,a,b,s=4):
    c.r(x,y,w,h,a)
    for j in range(y+s-1,y+h,s): c.r(x,j,w,1,b)
    for i in range(x+s-1,x+w,s): c.r(i,y,1,h,b)
def boards(x,y,w,h,a,b,s=4):
    c.r(x,y,w,h,a)
    for j in range(y+s-1,y+h,s): c.r(x,j,w,1,b)
def ac(x,y,facing=1):
    c.box(x,y,13,9,'n5','n6','n3'); c.r(x+2,y+2,6,5,'n2'); c.r(x+3,y+3,4,3,'n4'); c.p(x+4,y+4,'n1'); c.p(x+5,y+4,'n1')
    c.r(x+9,y+2,2,1,'n3'); c.r(x+9,y+4,2,1,'n3'); c.r(x+1,y+9,1,2,'n3'); c.r(x+11,y+9,1,2,'n3')
def pipe(x,y,h,col='n4'):
    c.r(x,y,1,h,'n5'); c.r(x+1,y,1,h,'n2')
    for j in range(y+6,y+h,14): c.r(x-1,j,4,1,'n3')
def win(x,y,w,h,kind,sill=True):
    """kinds: dark, warm, cool, blind, person, curtain, plants"""
    c.r(x-1,y-1,w+2,h+2,'n1')
    base={'dark':'n2','warm':'w6!','cool':'c5!','blind':'w5!','person':'w6!','curtain':'m5!','plants':'w6!','tv':'c4!'}[kind]
    c.r(x,y,w,h,base)
    if kind=='dark': c.line(x+1,y+h-2,x+h-3,y+1,'n4'); c.line(x+3,y+h-2,x+h-1,y+1,'n3')
    if kind in('warm','person','plants'): c.r(x,y,w,1,'w7!'); c.r(x,y+h-2,w,2,'w5!')
    if kind=='blind':
        for j in range(y+1,y+h,2): c.r(x,j,w,1,'w4!')
    if kind=='curtain':
        for i in range(x,x+w,3): c.r(i,y,1,h,'m4!')
        c.r(x+w//2-1,y,2,h,'m6!')
    if kind=='cool': c.r(x,y,w,1,'c6!'); c.r(x,y+h-2,w,2,'c4!')
    if kind=='tv': c.r(x+2,y+h-5,6,4,'c6!'); c.r(x,y,w,2,'c3!')
    if kind=='person': c.r(x+w//2-2,y+h-5,5,5,'n1!'); c.r(x+w//2-1,y+h-8,3,3,'n1!')
    if kind=='plants':
        for i in range(x+1,x+w-1,3): c.r(i,y+h-3,2,2,'g3!'); c.p(i,y+h-4,'g4!')
    c.r(x+w//2,y,1,h,'n1')
    if sill: c.r(x-2,y+h+1,w+4,1,'n5'); c.r(x-2,y+h+2,w+4,1,'n1')
def rail(x,y,w,h,col='n5',gap=3):
    c.r(x,y,w,1,col); c.r(x,y+h-1,w,1,col)
    for i in range(x,x+w,gap): c.r(i,y,1,h,col)
def tank(x,y):
    c.r(x+1,y+16,1,8,'n4'); c.r(x+8,y+16,1,8,'n4'); c.r(x+15,y+16,1,8,'n4'); c.line(x+1,y+23,x+8,y+17,'n3'); c.line(x+15,y+23,x+8,y+17,'n3')
    c.r(x,y+3,17,13,'n4'); c.r(x+2,y+1,13,2,'n5'); c.r(x+5,y,7,1,'n6'); c.r(x+1,y+3,3,13,'n5'); c.r(x+13,y+3,4,13,'n3'); c.r(x,y+7,17,1,'n3'); c.r(x,y+12,17,1,'n3'); c.r(x+2,y+4,1,3,'n7')
def antenna(x,y,h):
    c.r(x,y,1,h,'n5'); c.r(x-4,y+2,9,1,'n5'); c.r(x-3,y+5,7,1,'n5'); c.r(x-2,y+8,5,1,'n5')
    for i in(-4,-1,2,4): c.p(x+i,y+1,'n5')
def vsign(x,y,letters,hue,w=11,round_=False,sp=9):
    h=len(letters)*sp+3; lo=hue+'2'
    c.r(x-1,y-1,w+2,h+2,'n0'); c.r(x,y,w,h,lo+'!'); 
    c.r(x,y,w,1,hue+'5!'); c.r(x,y+h-1,w,1,hue+'5!'); c.r(x,y,1,h,hue+'5!'); c.r(x+w-1,y,1,h,hue+'4!')
    for i,l in enumerate(letters): g(l,x+(w-7)//2,y+2+i*sp,hue+'7!')
    c.r(x-4,y+3,3,1,'n4'); c.r(x-4,y+h-5,3,1,'n4')
    c.light(x+w//2,y+h//2,hue,40,1.5)
def lantern(x,y,big=False):
    c.r(x+3,y-3,1,3,'n5'); c.r(x+2,y,4,1,'n2!')
    for j,(o,w) in enumerate([(1,6),(0,8),(0,8),(0,8),(0,8),(0,8),(1,6)]):
        c.r(x+o,y+1+j,w,1,'r5!' if j%2 else 'r6!'); c.r(x+o+w-2,y+1+j,2,1,'r4!')
    c.r(x+2,y+3,2,3,'w7!'); c.r(x+2,y+8,4,1,'n2!'); c.p(x+3,y+9,'r5!'); c.p(x+3,y+10,'r4!')
    c.light(x+4,y+5,'r',22,1.4)
def bike(x,y):
    s="""
......................
...kk.............hh..
..kkkk...........hh...
....f............f.h..
....f...........ff....
....ffffffffffffff....
....f.f........ff.....
..ooofof......fof.o...
.oo..fofo....fofo..oo.
.o..f.f.o...f.o.f...o.
o..f..o.f..ff.o.f....o
o..fffcfffff..o.o....o
o....o..o.....o......o
.o......o......o....o.
.oo....oo......oo..oo.
...oooo..........oo...
"""
    s="\n".join(r[:22] for r in s.strip('\n').split('\n'))
    c.spr(x,y-15,s,{'k':'n1!','h':'n7!','f':'c5!','o':'n5!','c':'n7!'})
def vending(x,y,hue,body):
    """22x35 machine: drinks in lit rows, buttons, coin slot, flap"""
    c.r(x,y-35,22,34,body+'4'); c.r(x,y-35,22,1,body+'6'); c.r(x,y-35,1,34,body+'5'); c.r(x+20,y-35,2,34,body+'2'); c.r(x+1,y-1,3,1,'n0'); c.r(x+17,y-1,3,1,'n0')
    c.r(x+2,y-32,17,17,hue+'7!'); c.r(x+2,y-33,17,1,hue+'6!')
    cans='rgwcrmgwrc'
    for row in range(3):
        for i in range(5):
            k=cans[(row*3+i*7)%10]; X=x+3+i*3+(i>2); Y=y-31+row*5
            c.r(X,Y,2,3,k+'4!'); c.p(X,Y,k+'6!')
        c.r(x+2,y-28+row*5,17,1,'n5!')
        for i in range(5): c.p(x+3+i*3+(i>2),y-28+row*5,'r6!' if (i+row)%4==1 else 'g6!')
    c.r(x+3,y-12,8,5,body+'2')
    c.r(x+13,y-13,5,6,'n2'); c.r(x+14,y-12,3,1,'g6!'); c.r(x+15,y-10,1,2,'n6'); c.r(x+4,y-5,13,3,'n1'); c.r(x+4,y-6,13,1,body+'5')
    c.light(x+11,y-20,hue,36,1.7); c.light(x+11,y+4,hue,30,1.9,1.8)
def pole(x,top,tr=True):
    c.r(x,top,3,G-top+4,'n4'); c.r(x,top,1,G-top+4,'n5'); c.r(x+2,top,1,G-top+4,'n2')
    for j in range(top+10,G-12,7): c.r(x-2,j,2,1,'n4') if j//7%2 else c.r(x+3,j,2,1,'n4')
    for j,w in((top+4,27),(top+13,21)):
        c.r(x+1-w//2,j,w,2,'n4'); c.r(x+1-w//2,j,w,1,'n5')
        for i in(1-w//2,6-w//2,w//2-5,w//2): c.r(x+i,j-3,2,3,'n6'); c.p(x+i,j-3,'n7')
    if tr:
        c.r(x+5,top+19,9,14,'n4'); c.r(x+5,top+19,9,1,'n6'); c.r(x+5,top+20,2,13,'n5'); c.r(x+12,top+20,2,13,'n3'); c.r(x+3,top+22,2,1,'n4'); c.r(x+3,top+29,2,1,'n4'); c.r(x+7,top+17,1,2,'n6'); c.r(x+11,top+17,1,2,'n6')
    for j in range(8): 
        for i in range(3): c.p(x+i,G-18+j,'w5' if (i+j)%4<2 else 'n1')
CAT="""
..#...#......
..##.##......
..#####......
..#o#o#......
..#####......
...###.......
...####......
..######.....
..#######...#
..#######...#
..########.##
..##.#######.
"""
def cat(x,y):   # sits on y
    c.spr(x,y-12,CAT,{'#':'n0!','o':'w6!'})
    for i,j in((2,0),(6,0),(2,2),(9,8),(10,10)): c.p(x+i,y-12+j,'n5!')
def plant(x,y,k=0):
    c.r(x,y-4,6,4,'w3'); c.r(x,y-4,6,1,'w4'); c.r(x+4,y-3,2,3,'w2')
    if k==0:
        for dx,dy in((0,-6),(2,-8),(4,-6),(1,-5),(3,-5),(5,-7),(2,-6),(-1,-7),(3,-9)): c.p(x+dx,y+dy,'g5' if dy<-6 else 'g4')
    else:
        for j in range(5,14): c.p(x+2+(j%3==0),y-j,'g4'); c.p(x+1+(j%4)*1,y-j,'g5' if j%2 else 'g3')
def crate(x,y): 
    c.box(x,y-7,11,7,'w4','w5','w2'); c.r(x+1,y-4,9,1,'w2'); 
    for i in(3,7): c.r(x+i,y-6,1,2,'w2')
def bags(x,y):
    for dx,w,h in((0,9,7),(7,8,6)):
        c.r(x+dx+1,y-h,w-2,h,'n3'); c.r(x+dx,y-h+2,w,h-2,'n3'); c.r(x+dx+w//2-1,y-h-2,2,2,'n4'); c.r(x+dx+2,y-h+1,2,2,'n5'); c.p(x+dx+w-3,y-2,'n1'); c.p(x+dx+3,y-3,'n4')
def cone(x,y):
    for j,(o,w) in enumerate([(3,1),(3,1),(2,3),(2,3),(2,3),(1,5),(1,5),(0,7)]): c.r(x+o,y-8+j,w,1,('w5','w5','w5','n7','n7','w5','w5','w4')[j])
def person(x,y):  # umbrella, coat, seen from the side
    c.spr(x,y-33,"""
.......p.......
....ppppppp....
..ppqqpppppqp..
.pqpppppppppqp.
ppppppppppppppp
p..p..ps.p..p.p
.......s.......
......hhh......
......hhh......
......ff.......
.....cccc......
....cccccc.....
....ccccccs....
....ccccssf....
....cccccc.....
....cccccc.....
....cccccc.....
....cccccc.....
....cccccc.....
....cccccc.....
....cccccc.....
....cccccc.....
.....l..l......
.....l..l......
.....l..l......
.....l..l......
.....l..l......
.....l..ll.....
....ll...l.....
....l....ll....
....bb...bb....
""",{'p':'r4','q':'r5','s':'n6!','h':'n0!','f':'w5!','c':'n5!','l':'n1!','b':'n0!'})
    c.r(x+4,y-23,1,11,'m5!'); 
# ---------- the street, left to right
def shrine():   # 0..112
    c.r(0,G-30,118,30,'n2')
    for i in range(0,118,9): c.r(i,G-30,8,29,'n3'); c.r(i,G-30,1,29,'n4')
    c.r(0,G-33,118,3,'n4'); c.r(0,G-33,118,1,'n5')
    # tree crowns, built from leaf clusters
    leaf="""
...aaa....
.aabbba...
aabbcbbaa.
abbccbbbaa
abbbbbbaaa
.aabbbaad.
..aaaadd..
"""
    c.r(24,150,5,80,'w1'); c.r(24,150,1,80,'w3'); c.line(26,176,44,160,'w2'); c.line(27,176,45,160,'w1'); c.line(24,168,10,154,'w2')
    for X,Y,R in((14,146,17),(32,138,19),(48,148,14),(4,158,13),(28,152,18)):
        for j in range(-R,R+1):
            q=round((R*R-j*j)**.5*(1.05)); q-=(j%3==0); c.r(X-q,Y+round(j*.8),2*q,1,'g1')
    for x,y in [(-4,140),(8,128),(18,120),(30,122),(40,132),(48,144),(4,150),(14,138),(26,134),(36,144),(44,156),(-2,160),(20,148),(30,154),(2,134),(24,126),(36,136),(10,146),(44,148),(8,160),(34,160)]:
        k=(x+y*2)//46-5   # brighter towards the moon at the upper right
        c.spr(x,y,leaf,{'a':'g2','b':'g3' if y<150 else 'g2','c':'g4' if y<136 else 'g3','d':'g1'})
    # torii
    for x in(60,98):
        c.r(x,G-62,5,62,'r5'); c.r(x,G-62,1,62,'r6'); c.r(x+3,G-62,2,62,'r3'); c.r(x-1,G-5,7,5,'n2'); c.r(x-1,G-5,7,1,'n4')
    c.r(54,G-52,55,4,'r5'); c.r(54,G-52,55,1,'r6'); c.r(54,G-49,55,1,'r3')
    c.r(50,G-67,63,5,'r5'); c.r(50,G-67,63,1,'r6'); c.r(50,G-63,63,1,'r3'); c.r(46,G-70,71,3,'n2'); c.r(46,G-70,71,1,'n4'); c.r(44,G-72,5,3,'n2'); c.r(114,G-72,5,3,'n2')
    c.box(78,G-61,8,9,'n2','w5','w4'); c.r(80,G-59,4,1,'w6'); c.r(80,G-57,4,1,'w6'); c.r(80,G-55,4,1,'w6'); c.r(82,G-59,1,5,'w4')
    c.line(65,G-46,97,G-46,'w4'); 
    for i,x in enumerate(range(68,97,7)): c.r(x,G-45,1,3+(i%2),'n7'); c.r(x+1,G-43,1,3,'n6')
    # stone steps and lantern
    for k in range(4): c.r(66-k,G-12+k*3,32+2*k,3,'n4'); c.r(66-k,G-12+k*3,32+2*k,1,'n6')
    c.r(66,G-34,32,22,'n1'); c.r(74,G-30,16,18,'n2'); c.r(78,G-25,8,10,'w5!'); c.r(80,G-25,1,10,'w3!'); c.r(83,G-25,1,10,'w3!'); c.r(72,G-34,20,4,'n3')
    X=38; c.r(X+3,G-16,5,13,'n5'); c.r(X+3,G-16,1,13,'n6'); c.r(X,G-3,11,3,'n4'); c.r(X+1,G-19,9,3,'n5'); c.r(X+2,G-25,7,6,'n4'); c.r(X+4,G-24,3,4,'w7!'); c.r(X,G-27,11,2,'n5'); c.r(X+2,G-29,7,2,'n5'); c.r(X+5,G-31,1,2,'n6')
    c.light(X+5,G-21,'w',34,1.7); c.light(82,G-18,'w',30,1.6)
def apartments(x,top):   # 84 wide, balconies and a shuttered shop
    w=82; c.r(x,top,w,G-top,'n3'); c.r(x,top,2,G-top,'n5'); c.r(x+w-4,top,4,G-top,'n2'); c.r(x-1,top-3,w+2,3,'n4'); c.r(x-1,top-3,w+2,1,'n6')
    fl=[('warm','dark'),('dark','curtain'),('person','dark'),('tv','warm')]
    y=top+6; n=0
    while y<G-52:
        a,b=fl[n%4]; 
        for k,q in((0,a),(1,b)):
            X=x+7+k*36
            win(X,y,26,15,q,False); c.r(X-2,y+9,31,11,'n4'); c.r(X-2,y+9,31,1,'n6'); c.r(X-2,y+19,31,1,'n1')
            for i in range(X,X+28,3): c.r(i,y+11,1,7,'n2')
            if (n+k)%2: ac(X+15,y+9)
            elif n==1 or n==2:
                for i,(h_,w_) in enumerate((('c5',4),('n7',5),('r5',4),('n6',6))): c.r(X+1+i*7,y+3,w_,7,h_); c.r(X+1+i*7,y+9,w_,1,h_[0]+'3')
                c.r(X-1,y+2,28,1,'n6')
        y+=26; n+=1
    pipe(x+w-7,top+2,G-top-44); rail(x+4,top-11,40,8,'n4',4); antenna(x+60,top-20,17)
    # shutter shop
    c.r(x+3,G-38,w-8,38,'n2'); boards(x+6,G-30,46,30,'n4','n3',3); c.r(x+6,G-30,46,2,'n5'); c.r(x+6,G-2,46,2,'n2'); c.r(x+26,G-4,6,1,'n6')
    c.r(x+3,G-38,w-8,7,'g2'); c.r(x+3,G-38,w-8,1,'g4'); g('hon',x+10,G-38,'g5'); word('24H',x+22,G-37,'g4')
    c.spr(x+18,G-25,"""
a.........a....
aaa.....aaa....
a..aaaaa..a....
a.........a.b.b
a.bb...bb.a..b.
a....c....a....
.a..ccc..a.b.b.
..aaaaaaa...b..
""",{'a':'m5','b':'c5','c':'r5'})
    c.r(x+56,G-29,15,29,'n1'); c.r(x+57,G-28,13,28,'w2'); c.r(x+59,G-25,9,9,'w4!'); c.r(x+63,G-25,1,9,'w2!'); c.p(x+67,G-13,'w6')
def ramen(x):    # the focal point: 98 wide, one low house
    w=98; r=G-70
    # upper floor: old boards, window, sign
    boards(x+4,r+10,w-8,26,'w2','w1',4); c.r(x+4,r+10,1,26,'w3')
    for i in(4,33,62,w-7): c.r(x+i,r+10,3,26,'w1'); c.r(x+i,r+10,1,26,'w3')
    win(x+10,r+15,20,13,'blind'); win(x+39,r+15,20,13,'plants'); 
    rail(x+37,r+23,25,7,'w4',3); ac(x+68,r+20); pipe(x+w-10,r+32,38)
    # tiled roof with curved rows
    for j in range(11):
        o=round(9-j*.9); c.r(x+o-3,r+j,w-2*o+6,1,'n4' if j%3 else 'n2')
        for i in range(x+o-3+(j//3%2)*2,x+w-o+3,4): 
            if j%3==1: c.r(i,r+j,2,1,'n5')
            if j%3==2: c.p(i+3,r+j,'n3')
    c.r(x+4,r-2,w-8,3,'n3'); c.r(x+4,r-2,w-8,1,'n6'); c.r(x+2,r-4,5,5,'n4'); c.r(x+w-7,r-4,5,5,'n4'); c.r(x-4,r+10,w+8,1,'n6'); c.r(x-4,r+11,w+8,1,'n1')
    # shop front
    y=r+37; c.r(x,y,w,G-y,'w1'); c.r(x,y,2,G-y,'w3'); c.r(x+w-2,y,2,G-y,'w3')
    # awning, red and cream stripes with scalloped edge
    for i in range(0,w+8):
        s=(i//6)%2; col=('r5','n7')[s]; dk=('r4','n6')[s]; X=x-4+i
        c.r(X,y-1,1,2,col[0]+('6' if not s else '7')); c.r(X,y+1,1,4,col); c.r(X,y+5,1,1,dk)
        if i%6 not in(0,5): c.p(X,y+6,dk)
    # lit interior
    c.r(x+5,y+9,62,G-y-9,'w6!'); c.r(x+5,y+9,62,3,'w5!')
    c.r(x+7,y+13,58,1,'w4!')                      # menu slips on the wall
    for i in range(8,64,6): c.r(x+i,y+14,3,4,'n7!'); c.p(x+i+1,y+15,'r4!'); c.p(x+i+1,y+16,'n2!')
    c.r(x+5,G-11,62,2,'w3!'); c.r(x+5,G-9,62,9,'w4!')
    for i in range(6,66,7): c.r(x+i,G-9,1,9,'w3!')
    for i,(hd,co) in enumerate((('n1!','c3!'),('n0!','r3!'),('w2!','n3!'))):   # guests on stools
        X=x+11+i*12; c.r(X+1,G-21,4,4,hd); c.r(X,G-17,6,7,co); c.r(X+1,G-9,4,1,'r4!'); c.r(X+2,G-8,1,7,'n1!'); c.r(X+1,G-1,3,1,'n1!')
    X=x+52; c.r(X+1,G-24,4,2,'n7!'); c.r(X+1,G-22,4,3,'w5!'); c.r(X,G-19,6,8,'n6!'); c.r(X+2,G-18,2,6,'n7!')      # cook
    for k in(0,1,2): c.p(X-5+k%2,G-14-k*2,'n7!'); 
    c.r(X-7,G-13,5,2,'n2!')
    for i in(5,26,47,66): c.r(x+i,y+7,1,G-y-7,'w1!')
    # noren curtain over the door side
    for i,ch in enumerate(('ra','-','me','n')):
        X=x+8+i*14; c.r(X,y+8,13,11,'r4!'); c.r(X,y+8,13,1,'r5!'); c.r(X+12,y+9,1,10,'r3!'); g(ch,X+3,y+10,'w7!')
    c.r(x+5,y+7,62,1,'w3!')
    # sliding door with paper lattice
    c.r(x+69,y+9,24,G-y-9,'w2'); c.r(x+71,y+11,20,G-y-19,'w5!')
    for i in range(75,91,5): c.r(x+i,y+11,1,G-y-19,'w3!')
    for j in range(y+16,G-9,6): c.r(x+71,j,20,1,'w3!')
    c.r(x+71,G-7,20,5,'w3'); c.r(x+80,y+9,2,G-y-9,'w2')
    lantern(x+1,y+10); lantern(x+w-9,y+10)
    c.light(x+40,G-18,'w',84,2.2); c.light(x+36,G+6,'w',70,2.3,1.8); c.light(x+80,G+4,'w',34,1.7,1.6)
def alley(x):    # 44 wide gap: steps going up, a lamp, a cat on the wall
    c.r(x,150,46,G-150,'n1'); c.r(x+6,176,32,G-176,'n0'); c.r(x+14,190,16,44,'m1'); c.r(x+20,206,5,8,'w4!')
    for k in range(9): c.r(x+8+k,G-4-k*4,30-2*k,4,'n3' if k%2 else 'n2'); c.r(x+8+k,G-4-k*4,30-2*k,1,'n5' if k<5 else 'n4')
    c.line(x+33,G-2,x+26,G-38,'n5'); c.line(x+33,G-14,x+26,G-48,'n5')
    bricks(x+34,G-34,12,34,'n4','n2',5,3); c.r(x+33,G-36,14,2,'n5'); plant(x+36,G-36,0)
def stack(x,top):   # tall narrow building with a stack of bar signs, 86 wide
    w=86; tiles(x,top,w,G-top,'n3','n2',4); c.r(x,top,2,G-top,'n5'); c.r(x+w-5,top,5,G-top,'n2'); c.r(x-1,top-4,w+2,4,'n4'); c.r(x-1,top-4,w+2,1,'n6')
    kinds=['curtain','cool','dark','warm','curtain','dark','person','blind']; n=0
    for y in range(top+7,G-48,23):
        for X in(x+22,x+46): win(X,y,17,12,kinds[n%8]); n+=1
    # outside stairs at the right edge
    for y in range(top+10,G-44,23):
        c.r(x+68,y+12,18,2,'n5'); c.r(x+68,y+14,18,1,'n1')
        for k in range(9): c.r(x+69+k*2-(0),y+12-k*0,1,1,'n6')
        c.line(x+69,y+12,x+84,y-9,'n5'); c.line(x+69,y+6,x+84,y-15,'n4'); rail(x+68,y+5,18,8,'n4',4)
    for i,(l,h) in enumerate((('sake','r'),('ka','c'),('hon','m'),('yu','w'))):   # stacked square signs
        y=top+8+i*17; 
        if y<G-54: c.r(x+4,y,15,15,'n0'); c.r(x+5,y+1,13,13,h+'2!'); c.r(x+5,y+1,13,1,h+'5!'); c.r(x+5,y+13,13,1,h+'4!'); g(l,x+(7 if l=='sake' else 8),y+3,h+'7!'); c.light(x+11,y+7,h,26,1.3)
    # bar door with neon
    y=G-40; c.r(x+2,y,w-8,40,'m1'); bricks(x+2,y+8,w-8,32,'m3','m1',6,3); c.r(x+2,y,w-8,8,'n1'); 
    c.r(x+10,y+13,16,27,'n0'); c.r(x+11,y+14,14,26,'m4'); c.r(x+14,y+17,8,9,'m6!'); c.r(x+18,y+17,1,9,'m3!'); c.r(x+22,y+29,1,3,'w6'); 
    c.r(x+34,y+15,34,15,'n0'); c.r(x+35,y+16,32,13,'c2!')
    for i,(b,h_) in enumerate((('g5',8),('w5',6),('r5',8),('c6',7),('m6',6),('w6',8),('g4',7))): c.r(x+37+i*4,y+28-h_,2,h_,b+'!'); c.p(x+37+i*4,y+27-h_,b+'!')
    c.r(x+35,y+28,32,1,'w4!')
    for i,ch in enumerate('BAR'): 
        for j,row in enumerate(F[ch].split('/')):
            for k,q in enumerate(row):
                if q=='#': c.r(x+36+i*9+k*2,y-3+j*2,2,2,'m7!')
    c.r(x+31,y+10,36,1,'m6!'); c.light(x+48,y+4,'m',60,2.1); c.light(x+18,G+4,'m',40,1.8,1.6); c.light(x+50,G+8,'m',52,1.8,2)
def lowroof(x):   # 92 wide: two floors, roof garden with tank and railing
    w=92; t=G-84; c.r(x,t,w,84,'n4'); boards(x,t,w,84,'n4','n3',6); c.r(x,t,1,84,'n6'); c.r(x+w-4,t,4,84,'n2'); c.r(x-1,t-3,w+2,3,'n5'); c.r(x-1,t-3,w+2,1,'n7')
    rail(x+2,t-13,58,11,'n5',4); tank(x+66,t-27); antenna(x+10,t-26,14); plant(x+22,t-3); plant(x+32,t-3,1); plant(x+42,t-3)
    win(x+8,t+10,22,15,'cool'); win(x+38,t+10,22,15,'dark'); ac(x+66,t+18); pipe(x+82,t+4,76)
    # laundry (coin wash) shop: teal light, round washers
    y=G-42; c.r(x+3,y,w-10,42,'n1'); c.r(x+3,y,w-10,9,'c3!'); c.r(x+3,y,w-10,1,'c6!'); c.r(x+3,y+8,w-10,1,'c5!')
    for i,ch in enumerate(('ko','i','n')): g(ch,x+9+i*9,y+1,'c7!')
    word('24H',x+58,y+2,'w7!')
    c.r(x+6,y+11,w-16,29,'c5!'); c.r(x+6,y+11,w-16,2,'c7!'); c.r(x+6,y+34,w-16,6,'c3!')
    for i in range(4):
        X=x+9+i*12; c.r(X,y+16,11,18,'n7!'); c.r(X,y+16,11,1,'c7!'); c.r(X+10,y+17,1,17,'n5!'); c.r(X+2,y+17,3,1,'r5!'); c.p(X+8,y+17,'g6!')
        c.spr(X+1,y+21,"..###../.#abb#./#aabbb#/#abbcb#/#bbccb#/.#bcb#./..###..".replace('/','\n'),{'#':'n4!','a':'c6!','b':'c3!','c':'c2!'})
    c.r(x+62,y+11,18,31,'n2'); c.r(x+63,y+12,16,30,'c4!'); c.r(x+63,y+12,16,1,'c6!'); c.line(x+65,y+36,x+76,y+15,'c5!'); c.line(x+68,y+38,x+78,y+19,'c5!'); c.r(x+70,y+26,1,5,'n1!')
    c.light(x+42,G-24,'c',62,1.8); c.light(x+42,G+8,'c',64,2.0,2)
def hotel(x,top):  # 78 wide, balconies hidden, big vertical sign
    w=78; bricks(x,top,w,G-top,'m2','m1',7,4); c.r(x,top,2,G-top,'m4'); c.r(x+w-4,top,4,G-top,'m1'); c.r(x-1,top-4,w+2,4,'n4'); c.r(x-1,top-4,w+2,1,'n6')
    kinds=['dark','warm','curtain','dark','blind','cool','dark','person','warm','dark']; n=0
    for y in range(top+8,G-46,22):
        for X in(x+18,x+40): win(X,y,14,12,kinds[n%10]); n+=1
        ac(x+59,y+3)
    vsign(x+3,top+16,['ho','te','ru'],'m',11,sp=10)
    y=G-36; c.r(x+6,y,w-14,36,'n1'); c.r(x+4,y-3,w-10,4,'n5'); c.r(x+4,y-3,w-10,1,'n7')
    c.r(x+12,y+5,22,31,'w5!'); c.r(x+12,y+5,22,3,'w7!'); c.r(x+22,y+5,2,31,'w2!'); c.r(x+12,y+26,22,1,'w4!'); 
    c.r(x+42,y+8,22,17,'n2'); c.r(x+43,y+9,20,15,'w4!'); 
    for i in range(3): c.r(x+45+i*6,y+11,4,5,'n7!'); c.r(x+45+i*6,y+18,4,4,'w6!')
    plant(x+36,G,1); plant(x+66,G,1); c.light(x+23,G-12,'w',46,1.8); c.light(x+23,G+6,'w',42,2,2)
def konbini(x):   # bright corner shop, 116 wide
    w=W-x; t=G-52
    c.r(x,t,w,52,'n5'); c.r(x,t,w,1,'n7'); c.r(x,t+3,w,11,'n7!'); c.r(x,t+4,w,2,'g5!'); c.r(x,t+7,w,2,'w6!'); c.r(x,t+10,w,2,'c5!'); c.r(x+8,t+2,26,13,'n7!'); 
    for i,ch in enumerate('24H'): 
        for j,row in enumerate(F[ch].split('/')):
            for k,q in enumerate(row):
                if q=='#': c.r(x+10+i*8+k*2,t+4+j*2,2,2,'c4!')
    c.r(x+3,t+17,w-3,35,'c6!'); c.r(x+3,t+17,w-3,2,'c7!')
    for i in range(x+12,W,22): c.r(i,t+20,12,1,'c7!')
    for r_ in range(3):   # shelves of goods
        Y=t+27+r_*6
        for X in range(x+34,W-2,3): k='rgwcmwgr'[(X*5+r_*3)%8]; c.r(X,Y-3,2,4,k+('5!' if (X//3)%3 else '6!'))
        c.r(x+32,Y+1,W,1,'n6!')
    c.r(x+32,t+45,W,7,'c4!')
    for X in range(x+3,W,27): c.r(X,t+16,2,36,'n4')
    c.r(x+6,t+19,22,33,'c5!'); c.r(x+16,t+19,2,33,'n5!'); c.r(x+6,t+19,22,1,'c7!'); c.r(x+14,t+34,1,5,'n1!'); c.r(x+19,t+34,1,5,'n1!')
    c.r(x+58,t+31,5,5,'n1!'); c.r(x+57,t+36,7,16,'n3!'); c.r(x+58,t+30,5,2,'w3!')
    c.r(x+36,t-1,40,1,'n5'); ac(x+60,t-10); ac(x+78,t-10); rail(x+2,t-9,50,9,'n4',5)
    c.light(x+50,G-10,'c',80,1.8); c.light(x+44,G+10,'c',78,2.1,2)
def behind(x,top,w,seed):   # houses in the second row, simpler and darker
    c.r(x,top,w,120,'n2!'); c.r(x,top,1,120,'n4!'); c.r(x,top,w,1,'n4!')
    for j in range(top+6,top+70,11):
        for i in range(x+5,x+w-7,11):
            k=(i*3+j*7+seed)%13; col='w5!' if k in(1,5) else 'm4!' if k==8 else 'n3!'; c.r(i,j,6,6,col); c.r(i+3,j,1,6,'n2!')
# ---------- street
def street():
    c.r(0,G,W,7,'n4'); c.r(0,G,W,1,'n5')
    for x in range(-6,W,14): c.line(x+3,G+1,x,G+6,'n3')
    c.r(0,G+3,W,1,'n3'); c.r(0,G+7,W,2,'n6'); c.r(0,G+9,W,1,'n1')
    for x in range(10,W,31): c.r(x,G+7,1,2,'n3')
    c.r(0,G+10,W,H-G-10,'n2')
    for y in range(G+11,H):
        for x in range(W):
            if (x*13+y*37+(x*y)%7)%41==0: c.p(x,y,'n3')
            elif (x*29+y*11)%67==0: c.p(x,y,'n1')
    # tactile paving, crossing, drain, stop letters
    for x in range(0,W,3): c.r(x,G+4,2,2,'w4')
    for k in range(7):
        for j in range(12): c.r(358+k*15-j,G+17+j,9,1,'n5')
    for x,y,w in((222,G+36,24),(566,G+34,22)):
        c.r(x+2,y-1,w-4,1,'n4'); c.r(x,y,w,3,'n3'); c.r(x+2,y+3,w-4,1,'n1'); 
        for i in range(x+3,x+w-3,3): c.p(i,y+1,'n1')
    c.r(0,G+38,W,1,'n4')
def reflect(out):
    """wet road: mirror what stands above, darker, broken into ripples"""
    pud=[(120,200,14,40),(196,330,11,36),(300,352,20,41),(420,520,12,34),(505,612,14,41),(640,730,12,38),(742,880,11,41),(20,110,16,36)]
    src=out.copy()
    for a,b,y0,y1 in pud:
        for y in range(G+y0,min(G+y1,H)):
            d=y-(G+9); j=(y-G-y0)/(y1-y0); sh=[0,1,1,0,-1,-1,0,2,0,-2][y%10]
            e=int(14*abs(j-.5)**2*4)+[0,3,1,5,2][y%5]
            for x in range(a+e,b-e):
                q=src[G-1-int(d*1.75),min(max(x+sh,0),W-1)]; h,l=divmod(int(q),8)
                if (y%4==3 and (x//5+y)%3) : continue
                nl=max(l-2,0) if l>=5 else max(l-1,1)
                if l>=5 or (x+y)%2==0 or h: out[y,x]=h*8+min(nl,5)
            
    return out
# ================= compose
sky(); clouds(); moon(196,100); far(); tower(262,206)
viaduct(206); train(638,206)
behind(108,182,14,1); behind(330,176,26,4); behind(432,190,22,2); behind(526,186,20,7); behind(700,186,60,5)
shrine(); apartments(116,132); alley(300)
stack(352,112); lowroof(440); hotel(536,126); 
# parking gap with a fence and mirror, 616..700
c.r(614,G-26,84,26,'n2'); 
for i in range(614,698,4):
    c.line(i,G-26,i+8,G-1,'n4'); c.line(i+8,G-26,i,G-1,'n3')
c.r(614,G-27,84,1,'n6')
for i in(614,642,670,697): c.r(i,G-28,2,28,'n5')
konbini(764); behind(700,150,64,9)
# corner house right of the parking lot
def corner(x):
    w=62; t=G-94; c.r(x,t,w,94,'n3'); boards(x,t,w,94,'n3','n2',5); c.r(x,t,1,94,'n5'); c.r(x+w-3,t,3,94,'n1'); c.r(x-1,t-3,w+2,3,'n4'); c.r(x-1,t-3,w+2,1,'n6')
    win(x+8,t+9,18,14,'curtain'); win(x+36,t+9,18,14,'warm'); win(x+8,t+34,18,14,'dark'); ac(x+38,t+38); tank(x+36,t-27); antenna(x+14,t-22,19)
    y=G-34; c.r(x+5,y,w-10,34,'n1'); c.r(x+3,y-4,w-6,5,'g3'); c.r(x+3,y-4,w-6,1,'g5')
    for i in range(x+3,x+w-3,4): c.r(i,y+1,2,1,'g3')
    c.r(x+8,y+5,28,20,'w5!'); c.r(x+8,y+5,28,2,'w6!')
    for i,k in enumerate('rgwmrgc'): c.r(x+10+i*4,y+15,2,8,k+'4!'); c.r(x+9+i*4,y+12,4,4,k+'5!'); c.p(x+10+i*4,y+11,k+'6!')
    c.r(x+6,y+25,32,9,'w2'); c.r(x+6,y+25,32,1,'w4'); c.r(x+42,y+6,13,28,'w2'); c.r(x+44,y+8,9,14,'w5!'); c.r(x+48,y+8,1,14,'w2!')
    for i in(7,16,27): plant(x+i,G,i%2)
    c.light(x+22,G-14,'w',46,1.8); c.light(x+22,G+6,'w',42,1.9,2)
corner(700)
street()
ramen(203)
# street furniture
vending(306,G,'c','r'); 
pole(346,104); pole(690,112,False); pole(116,118)
vsign(188,150,['ka','ra','o','ke'],'c',11)
bike(168,G+4); crate(196,G+2); plant(299,G+1,1); plant(203,G+1); bags(440,G+3)
cone(630,G+5); cone(646,G+5); person(421,G+5); bike(660,G+5); vending(616,G,'c','n'); 
# lamp over the alley and street lamp at the parking lot
c.r(652,G-74,2,74,'n4'); c.r(652,G-74,1,74,'n6'); c.r(640,G-75,14,2,'n5'); c.r(638,G-74,9,2,'w7!'); c.light(642,G-66,'w',44,1.2); c.light(640,G+8,'w',52,2.2,2.2)
# overhead wires last, in front of everything
def wires():
    for a,b,s,col in (((104,122),(334,108),16,'n0!'),((110,122),(340,108),19,'n0!'),((130,122),(359,108),15,'n0!'),((106,131),(338,117),24,'n0!'),((334,108),(677,116),20,'n0!'),((345,108),(690,116),24,'n0!'),((358,108),(703,116),18,'n0!'),((337,117),(680,125),30,'n0!'),((677,116),(879,92),12,'n0!'),((703,116),(879,96),16,'n0!'),((0,104),(104,122),10,'n0!'),((0,110),(116,122),12,'n0!'),((349,124),(440,176),8,'n0!'),((345,130),(300,192),6,'n0!'),((118,136),(203,192),8,'n0!')):
        c.wire(a[0],a[1],b[0],b[1],s,col)
wires()
cat(276,G-71)
first=reflect(c.render())
# second frame: the cat's tail goes down and the tower's red light goes out
c.r(285,G-79,4,8,'m2!'); c.r(285,G-73,4,2,'n0!'); c.r(287,G-72,3,1,'n0!'); c.p(289,G-73,'n0!')
c.r(262-1,206-76,3,1,'m1!'); c.p(262,206-77,'m1!')
second=reflect(c.render())
if __name__=='__main__':
    out=sys.argv[1]
    im=Image.fromarray(first.astype(np.uint8),'P'); im.putpalette(PAL.flatten().tolist())
    im.save(out+'/scene.png',optimize=True)
    # scene-2.png holds only the pixels that differ, on a transparent ground
    d=first!=second; rgba=np.zeros((H,W,4),np.uint8); rgba[d,:3]=PAL[second[d]]; rgba[d,3]=255
    Image.fromarray(rgba).save(out+'/scene-2.png',optimize=True)
    print('colours',len(np.unique(first)),'changed pixels in the second frame',d.sum())
