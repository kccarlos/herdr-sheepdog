// The small moving picture for "Add Sheepdog to your AI personal assistant": the setup page and the web app both use it.
// It needs tokens.css and fonts.css, plays once in 5 seconds and stands on its last frame. Add the class pm-wait to hold it.
// It is drawn in rem, so it grows with the reader's text; its parent must be a .pic.
export const PLUGGED_IN = `<style>
.pm{--e:cubic-bezier(.2,.8,.2,1);margin:0 auto;position:relative;color:var(--fg)}
.pm *{box-sizing:border-box;margin:0}.pm i{font-style:normal}
.pm-box{border:1px solid var(--line);border-radius:1.125rem;background:var(--card)}
.pm-hd{font:600 1rem/1.25 Outfit,Inter,system-ui,sans-serif}
.pm-rw{display:flex;align-items:center;gap:.5rem;min-height:2.1rem;font-weight:500}
.pm-rw:before{content:"";flex:none;width:.6rem;height:.6rem;border-radius:50%;background:var(--c)}
.pm-rw span+span{margin-left:auto;font-size:.875rem}.pm-sw{display:grid;color:var(--t,var(--c))}.pm-sw *{grid-area:1/1}
.pm-nd{--c:var(--blocked);--t:var(--primary-text)}.pm-wk{--c:var(--working)}.pm-dn{--c:var(--done)}
.pm-fl{opacity:0;color:var(--working)}
.pm-sk,.pm-dg,.pm-rg{position:absolute;border-radius:50%}.pm-sk{border:2px dashed var(--primary-text);background:var(--bg)}
.pm-dg{display:grid;place-items:center;border:2px solid var(--done);background:var(--card)}.pm-rg{border:3px solid var(--done);opacity:0}
.pm-wi,.pm-w1,.pm-w2{position:absolute;background:var(--done);transform-origin:0 0}.pm-w2:after{content:"";position:absolute;left:0;bottom:0;width:var(--ft);height:4px;background:inherit}
.pm-tr{position:absolute}.pm-run{position:absolute;inset:0;opacity:0}.pm-run:after{content:"";position:absolute;width:.75rem;height:.75rem;border-radius:50%;background:var(--done)}
.pm-pl{position:absolute;border:1.5px solid var(--blocked);border-radius:1rem;background:var(--card)}
.pm-bt{position:relative;display:grid}.pm-bt>*{grid-area:1/1}
.pm-go,.pm-ok{border-radius:99px;padding:.45rem .2rem;font-weight:600;text-align:center;background:var(--primary);color:var(--on-primary)}
.pm-ok{background:var(--card);color:var(--done);box-shadow:inset 0 0 0 1.5px var(--done)}
.pm-yo{position:absolute;display:flex;align-items:flex-start;filter:drop-shadow(0 1px 2px rgba(0,0,0,.3))}
.pm-yo svg{flex:none;width:1.375rem;height:1.625rem;fill:var(--fg);stroke:var(--card);stroke-width:1.5}
.pm-yo b{margin:.95rem 0 0 -.2rem;padding:.1rem .55rem;border-radius:99px;background:var(--fg);color:var(--bg);font-size:.8125rem;font-weight:600}
.pm-s{margin:.75rem auto 1rem;max-width:21.25rem;min-width:19rem;height:11.375rem;font-size:.8125rem;line-height:1.25}
.pm-s .pm-ch,.pm-s .pm-ag{position:absolute;top:0;height:11.375rem;padding:.65rem .55rem;border-radius:1rem;white-space:nowrap}.pm-s .pm-ch{left:0;width:6.25rem}.pm-s .pm-ag{right:0;width:6.5rem}
.pm-s .pm-hd{font-size:.875rem;line-height:1.15;height:2.1rem}
.pm-s .pm-b{position:absolute;left:.6rem;width:80%;height:.5rem;border-radius:.5625rem;background:var(--line)}.pm-s .pm-q{left:auto;right:.6rem;width:50%;height:.75rem;border-radius:.5625rem .5625rem 3px .5625rem;background:var(--muted);opacity:.55}
.pm-s .pm-rw{min-height:1.6rem;gap:.35rem}
.pm-s .pm-sk,.pm-s .pm-dg,.pm-s .pm-rg{left:4.625rem;top:3rem;width:3.25rem;height:3.25rem}.pm-s .pm-dg img{width:2.375rem;height:auto}
.pm-s .pm-wi{left:7.875rem;right:6.5rem;top:4.5625rem;height:2px}.pm-s .pm-w1{left:7.875rem;right:7rem;top:4.5rem;height:4px}.pm-s .pm-w2{--ft:.75rem;right:7rem;width:4px;top:4.5rem;height:2.25rem}
.pm-s .pm-tr{left:7.875rem;right:7.25rem;top:4.3125rem;height:.625rem}.pm-s .pm-run:after{width:.625rem;height:.625rem}
.pm-s .pm-pl{left:6.5rem;right:7.1875rem;max-width:6.625rem;top:6.8125rem;padding:.4rem .4rem .45rem;border-radius:.8125rem;font-weight:600}
.pm-s .pm-bt{margin-top:.3rem}.pm-s .pm-go,.pm-s .pm-ok{padding:.25rem 0}.pm-s .pm-yo{right:-1.875rem;top:1rem}.pm-s .pm-yo b{font-size:.75rem}
/* It fits its box, whatever the window: smaller in a narrow one, and gone where even that would not fit (large text). */
.pic{container-type:inline-size;min-width:0}
@container(max-width:18.99rem){.pm-s{zoom:.8}}@container(max-width:15.19rem){.pm-s{display:none}}
/* As written above, the drawing is its last frame: that is what reduced motion and paper show. Below: how it gets there. */
@media screen and (prefers-reduced-motion:no-preference){
.pm [style*="--at"]{animation:pm-in .5s var(--e) calc(var(--at)*1s) both}
.pm .pm-fl{animation:pm-flash calc(var(--for)*1s) linear calc(var(--at)*1s) both}
.pm.pm-still *,.pm.pm-still :before{animation:none!important}
.pm.pm-wait *,.pm.pm-wait :before,.pm:has(.pm-pz input:checked) *,.pm:has(.pm-pz input:checked) :before{animation-play-state:paused!important}
.pm .pm-run{animation:pm-run var(--rt,.8s) cubic-bezier(.45,0,.3,1) calc(var(--at)*1s) both}.pm .pm-bk{animation-direction:reverse}
.pm-s{--rt:.5s;--tx:100%;--ty:0;--px:3.5rem;--py:0px;--lx:0;--ly:1;--cx:-3.75rem}
.pm-s .pm-b{animation-name:pm-fade!important}
.pm-s .pm-dg{animation:pm-plug .8s cubic-bezier(.5,0,.2,1) .15s both}.pm-s .pm-rg{animation:pm-ring .5s ease-out .85s none,pm-ring .5s ease-out 3.75s none}
.pm-s .pm-wi{animation:pm-line .3s var(--e) .95s both}.pm-s .pm-w1{animation:pm-line .25s ease-in 3.8s both}.pm-s .pm-w2{animation:pm-down .2s ease-out 4s both}
.pm-s .pm-pl{animation:pm-card .5s var(--e) 2.6s both}.pm-s .pm-yo{animation:pm-you .6s cubic-bezier(.4,0,.2,1) 2.85s both}
.pm-s .pm-go{animation:pm-press .3s ease 3.45s both}.pm-s .pm-ok{animation:pm-fade .2s ease 3.7s both}
.pm-s .pm-dn:before{animation:pm-wk .55s linear 4.1s both}
}
@keyframes pm-in{from{opacity:0;transform:translateY(.5rem)}}
@keyframes pm-fade{from{opacity:0}}
@keyframes pm-flash{0%{opacity:0}8%,92%{opacity:1}to{opacity:0}}
@keyframes pm-wk{from,99%{background:var(--working)}}
@keyframes pm-plug{from{transform:translate(var(--px),var(--py))}82%{transform:translate(calc(var(--px)*-.04),calc(var(--py)*-.05))}}
@keyframes pm-ring{from{opacity:.9;transform:scale(1)}to{opacity:0;transform:scale(1.45)}}
@keyframes pm-line{from{transform:scale(var(--lx),var(--ly))}}
@keyframes pm-down{from{transform:scaleY(0)}}
@keyframes pm-run{0%{opacity:0;transform:translate(0,0)}12%,88%{opacity:1}to{opacity:0;transform:translate(var(--tx),var(--ty))}}
@keyframes pm-card{from{opacity:0;transform:translate(var(--cx),1.25rem) scale(.8)}}
@keyframes pm-you{from{opacity:0;transform:translate(2.5rem,3.75rem)}}
@keyframes pm-press{40%{transform:scale(.92);filter:brightness(.88)}}
</style>
<div class="pm pm-s" role="img" aria-label="Sheepdog plugs into your AI personal assistant. It can tell it how your herdr agents are doing. It gets the plan you worked out there. Once you press Start, Sheepdog hands the work to your herdr agents.">
<div class="pm-box pm-ch"><p class="pm-hd">AI personal<br>assistant</p><i class="pm-b pm-q" style="--at:1.1;top:6.75rem"></i><i class="pm-b" style="--at:2;top:7.875rem"></i><i class="pm-b pm-q" style="--at:2.3;top:8.875rem"></i><i class="pm-b" style="--at:2.5;top:10rem;width:56%"></i></div>
<div class="pm-box pm-ag"><p class="pm-hd">herdr agents</p><p class="pm-rw pm-nd" style="--at:1.6;color:var(--t)">needs you</p><p class="pm-rw pm-wk" style="--at:1.7;color:var(--c)">working</p><p class="pm-rw pm-dn" style="--at:4.05"><span class="pm-sw"><i style="--at:4.6;color:var(--c)">built</i><i class="pm-fl" style="--at:4.05;--for:.65">building</i></span></p></div>
<i class="pm-sk"></i><i class="pm-wi"></i><i class="pm-w1"></i><i class="pm-w2"></i><i class="pm-tr"><i class="pm-run" style="--at:1.2"></i><i class="pm-run pm-bk" style="--at:1.75"></i></i><i class="pm-rg"></i><span class="pm-dg"><img alt="" src="/static/logo-color.svg"></span>
<div class="pm-pl">Plan<div class="pm-bt"><span class="pm-go">Start</span><span class="pm-ok">✓ Started</span><span class="pm-yo"><svg viewBox="0 0 22 26"><path d="M3 2l15 13.5-7 .8 4 7.5-3.2 1.6-3.9-7.6L3 22.5z"/></svg><b>You</b></span></div></div>
</div>`;

/** Plays it once in root: after that it stands on its last frame, also when its place is hidden and shown again.
 * Call what this returns after root was drawn anew. */
export function playOnce(root) {
  let seen = false;
  root.addEventListener('animationstart', (e) => { if (e.target.closest('.pm')) seen = true; });
  root.addEventListener('animationend', (e) => {
    const pm = e.target.closest('.pm');
    if (pm?.getAnimations({ subtree: true }).every((a) => a.playState !== 'running')) pm.classList.add('pm-still');
  });
  return () => { if (seen) root.querySelector('.pm')?.classList.add('pm-still'); };
}
