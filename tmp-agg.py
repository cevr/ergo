import sys,collections
C=collections.Counter();odd=[];imp=collections.Counter();W=F=P=NW=0
for l in open(sys.argv[1],errors='replace'):
    if not l.startswith('@fact '): continue
    _,d,r=l.rstrip('\n').split(' ',2)
    if r.startswith('cnt '):
        k=dict(x.split('=') for x in r[4:].split())
        P+=1;NW+=k['walk']=='true';W+=int(k['withs']);F+=int(k['facts'])
        if k['withs']!=k['facts']: odd.append((d,k['withs'],k['facts']))
    elif r.startswith('acq '):
        w=r.split(': ',1)[1]
        if w.startswith('n='): C['known']+=1; C['built']+=int(w[2:])
        elif w.startswith('import'): C['import']+=1; imp[w]+=1
        elif w in('value','refused','local'):
            C[w]+=1
            if w!='value': odd.append((d,r))
print(sys.argv[2],'packages',P,'walked',NW,'with operands',W,'facts',F,dict(C)); print('  imports',imp.most_common(8)); print('  odd',odd[:25],len(odd))
