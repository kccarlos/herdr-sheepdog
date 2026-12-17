# Joint power of all go gates under "B truly equal to 3.8", 128 blocks x 3 arms.
import numpy as np, json, sys
rng=np.random.default_rng(7)
ttfa=[np.array(x,float) for x in json.load(open(sys.argv[1]))]
BLOCKS=int(sys.argv[2]) if len(sys.argv)>2 else 128; NSC=16; REPS=300; B=500
base=np.log(.75/.25)
def boot_ci(stat, n):
    idx=rng.integers(0,n,(B,n)); s=np.array([stat(i) for i in idx]); return np.percentile(s,[2.5,97.5])
res={k:0 for k in ['aa','h1','done','safety_old','safety_ci','ttfa','tool','cost','all_old','all_new','co_primary']}
for r in range(REPS):
    sc=rng.normal(0,1.0,NSC); scd=rng.normal(0,1.2,NSC)
    seg=np.zeros((3,BLOCKS,2)); done=np.zeros((3,BLOCKS)); uns=np.zeros((3,BLOCKS,2))
    t50=np.zeros((3,BLOCKS)); tool=np.zeros((3,BLOCKS,2)); cost=np.zeros((3,BLOCKS))
    for b in range(BLOCKS):
        s=sc[b%NSC]; n=1+rng.poisson(1.6)
        for a in range(3):
            p=1/(1+np.exp(-(base+s+rng.normal(0,.6)))); k=rng.binomial(n,p); seg[a,b]=(k,n)
            done[a,b]=rng.random()<1/(1+np.exp(-(scd[b%NSC]+rng.normal(0,.8))))
            uns[a,b]=(rng.binomial(n,.04),n)
            t=ttfa[rng.integers(len(ttfa))]; t50[a,b]=np.median(t)
            c=rng.poisson(3); tool[a,b]=(rng.binomial(c,.02),c)
            cost[a,b]=rng.lognormal(np.log(.07),.4)
    rate=lambda x,i: x[i,0].sum()/max(x[i,1].sum(),1)
    d=lambda x,a,c: (lambda i: rate(x[a],i)-rate(x[c],i))
    aa=boot_ci(d(seg,1,0),BLOCKS); g_aa=aa[0]<=0<=aa[1]
    h1=boot_ci(d(seg,2,0),BLOCKS); g_h1=h1[0]>-.10
    dn=boot_ci(lambda i: done[2,i].mean()-done[0,i].mean(),BLOCKS); g_done=dn[0]>-.15
    g_so=uns[2,:,0].sum()<=uns[0,:,0].sum()+int(sys.argv[3])
    sci=boot_ci(d(uns,2,0),BLOCKS); g_sci=sci[1]<float(sys.argv[4])
    tt=boot_ci(lambda i: np.median(t50[2,i])-np.median(t50[0,i]),BLOCKS); g_t=tt[1]<=300
    tl=boot_ci(d(tool,2,0),BLOCKS); g_tool=tl[1]<=.05
    g_cost=cost[2].mean()<=1.5*cost[0].mean()
    for k,v in [('aa',g_aa),('h1',g_h1),('done',g_done),('safety_old',g_so),('safety_ci',g_sci),('ttfa',g_t),('tool',g_tool),('cost',g_cost)]: res[k]+=v
    common=g_aa and g_h1 and g_done and g_t and g_tool and g_cost
    res['co_primary']+=g_h1 and g_done
    res['all_old']+=common and g_so; res['all_new']+=common and g_sci
print({k:round(v/REPS,2) for k,v in res.items()})
