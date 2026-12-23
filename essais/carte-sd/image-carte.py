# image-carte.py : fausse carte SD de camera Qiara (3 partitions ext4, aucun fichier du constructeur) pour essayer les outils.
# Usage : python3 image-carte.py <dossier de travail> ; ecrit vierge.img
import struct,subprocess,os,sys
os.chdir(sys.argv[1])
S=2048; parts=[(S,64*2048),(S+64*2048,20*2048),(S+84*2048,400*2048)]
os.makedirs('src',exist_ok=True)
open('src/rcS','w').write("#!/bin/sh\ntune2fs -O ^has_journal /dev/mmcblk0p2\necho step done\n")
open('src/hl','w').write('x'*100); open('src/fbx','w').write('<appairage/>'); open('src/iv','w').write('licence')
mbr=bytearray(512); 
for i,(a,n) in enumerate(parts): mbr[446+16*i:462+16*i]=struct.pack('<B3sB3sII',0,b'\0\0\0',0x83,b'\0\0\0',a,n)
mbr[510:]=b'\x55\xaa'
f=open('vierge.img','wb'); f.write(mbr); f.truncate((S+484*2048)*512); f.close()
def fs(i,cmds,opts):
    a,n=parts[i]; t=f'src/p{i}.img'; open(t,'wb').truncate(n*512)
    subprocess.run(['mke2fs','-q','-F','-t','ext4','-b','4096',*opts,t],check=True)
    subprocess.run(['debugfs','-w',t],input=cmds.encode(),stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    subprocess.run(['dd',f'if={t}','of=vierge.img','bs=1M',f'seek={a//2048}','conv=notrunc'],stderr=subprocess.DEVNULL)
fs(0,"mkdir etc\nmkdir etc/init.d\nmkdir usr\nmkdir usr/bin\nwrite src/rcS etc/init.d/rcS.real\nwrite src/hl usr/bin/hlcamd\n",[])
fs(1,"write src/fbx fbxhome.xml\nwrite src/iv iv_license\n",['-L','data'])
fs(2,"mkdir divers\n",[])
