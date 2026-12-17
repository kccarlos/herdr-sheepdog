import numpy as np, sys
rng=np.random.default_rng(1)
def sim(blocks, p=0.75, scen_sd=1.0, run_sd=0.6, segs_mean=2.6, delta=0.0, margin=0.08, reps=600, B=600):
    # logit model: scenario effect (shared by arms), run effect (per run), segments Bernoulli
    hits=0; widths=[]
    nscen=16
    base=np.log(p/(1-p))
    for _ in range(reps):
        sc=rng.normal(0,scen_sd,nscen)
        rowsA=[];rowsB=[]
        for b in range(blocks):
            s=sc[b%nscen]; n=max(1,rng.poisson(segs_mean-1)+1)
            for arm,rows,d in ((0,rowsA,0.0),(1,rowsB,delta)):
                lp=base+s+rng.normal(0,run_sd)
                pr=1/(1+np.exp(-lp))+d
                pr=min(max(pr,0),1)
                rows.append((rng.binomial(n,pr),n))
        a=np.array(rowsA);bb=np.array(rowsB)
        obs=bb[:,0].sum()/bb[:,1].sum()-a[:,0].sum()/a[:,1].sum()
        idx=rng.integers(0,blocks,(B,blocks))
        bs=bb[idx,0].sum(1)/bb[idx,1].sum(1)-a[idx,0].sum(1)/a[idx,1].sum(1)
        lo,hi=np.percentile(bs,[2.5,97.5]); widths.append((hi-lo)/2)
        hits+= lo>-margin
    return hits/reps, np.mean(widths)
for blocks in map(int,sys.argv[1:]):
    pw,w=sim(blocks); print(f"blocks {blocks}: P(non-inferior @-8pp | true 0)={pw:.2f}  mean CI half-width={w*100:.1f}pp")
    pw2,_=sim(blocks,delta=-0.10,reps=300); print(f"   P(false GO | true -10pp)={pw2:.2f}")

if __name__=="__main__" and False: pass
