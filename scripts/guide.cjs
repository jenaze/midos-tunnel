const {chromium}=require('playwright-core');
const fs=require('node:fs');
const out=process.env.GITHUB_WORKSPACE+'/docs/walkthrough/';
const origin='http://127.0.0.1:49192';
const ir='192.0.2.10', de='198.51.100.20', nl='203.0.113.30';
const nodes=[['ir','iran','IR-1',ir,-200,120],['de','kharej','DE-1',de,180,-110],['nl','kharej','NL-1',nl,260,210]].map(([id,kind,label,ip,x,y])=>({id,kind,role:kind,label,ip,host:ip,x,y,state:'ready',ssh_user:'root',ssh_port:22}));
const link={id:'l1',a:'ir',b:'de',kind:'direct',transport:'tls',port:24443,ports:'18080:8080',preset:'balance',carriers:2};
const pairs=[ir,'192.0.2.11'].flatMap(iran=>[de,'198.51.100.21'].map(abroad=>({iran,abroad})));
const cfg={name:'ir-web',mode:'client',ports:['18080:8080'],endpoints:[{transport:'tls',server:de+':24443'}],carriers:2,preset:'balance',stats_listen:'127.0.0.1:38001'};
const now=Math.floor(Date.now()/1000);
const tunnel={id:'ir-web',managed:true,config:cfg,unit:'midos-tunnel@ir-web.service',state:{active:'active'},stats:{version:'demo',uptime_s:320,carriers:[1,2].map(n=>({transport:'tls',peer:de+':24443',measured:true,rtt_ms:60+n,rtt_var_ms:2,retrans:0,up_since:now-220})),ports:[{port:18080,proto:'tcp',bytes_up:524288,bytes_down:6291456,streams_active:2,streams_total:6}]}};
const system={cpus:4,mem_total:8e9,mem_used:2e9,disk_used:10e9,disk_total:64e9,uptime_s:7205,iface:'eth0',load:'0.3',history:Array.from({length:60},(_,i)=>({cpu:15+3*Math.sin(i),rx:25000000+i*4e5,tx:12000000+i*2e5}))};
(async()=>{
const browser=await chromium.launch({channel:'chrome',headless:true});
try {
for(const lang of ['fa','en']){
 const tr=(a,b)=>lang==='fa'?a:b;
 fs.mkdirSync(out+lang,{recursive:true});
 const p=await browser.newPage({viewport:{width:1440,height:1030},locale:lang==='fa'?'fa-IR':'en-US'});
 p.setDefaultTimeout(4500);
 p.on('pageerror',e=>console.log('APP ERROR',e.message));
 await p.addInitScript(l=>localStorage.setItem('midos-lang',l),lang);
 let links=[],list=[],bond=false;
 await p.route('**/*',async r=>{
  const u=new URL(r.request().url());
  if(u.origin!==origin)return r.abort();
  if(!u.pathname.startsWith('/api/'))return r.continue();
  const data={nodes,links,self_role:'none'};
  const json={
   session:{hostname:'midos-demo',username:'demo',public_host:ir,version:'demo'},system,
   fleet:data,topology:{topology:data},tunnels:list,
   'tunnels/ir-web':tunnel,'tunnels/ir-web/peer':{command:'[ DEMO • private installation command hidden ]',config:JSON.stringify({mode:'server',listen:'0.0.0.0:24443',targets:'127.0.0.1',ports:['8080']},null,2)},
   usage:[{id:'ir-web',active:true,managed:true,month_bytes:128*2**30,total_bytes:380*2**30,limit_bytes:500*2**30}],
   audit:[{t:now-300,event:'login',ip:ir,detail:'demo'}],
   doctor:{checks:[{id:'template',title:'systemd',status:'ok',detail:'midos-tunnel@.service'},{id:'service',title:'ir-web',status:'ok',detail:'Active'},{id:'disk',title:'Disk',status:'ok',detail:'78%'}]},
   update:{current:'demo',latest:'demo'},'protocol-probe':{rtt:46,download:450,upload:280}
  }[u.pathname.slice(5)]||{};
  return r.fulfill({json});
 });
 const $=s=>p.locator(s);
 const wait=async()=>{await p.evaluate(()=>document.fonts.ready);await p.waitForTimeout(360)};
 const go=async path=>{await p.goto(origin+'/#/'+path);await p.reload();await $('main').waitFor();await p.addStyleTag({content:'* { animation-duration:0s!important; transition:none!important; caret-color:transparent!important } .doc-focus{outline:3px solid #ffc04d!important;outline-offset:3px!important;border-radius:8px}'});await wait()};
 const shot=async(name,target,focus)=>{
  await wait();
  if(focus)await focus.evaluate(el=>el.classList.add('doc-focus'));
  const opts={path:out+lang+'/'+name+'.jpg',quality:90,animations:'disabled'};
  if(target)await target.screenshot(opts);else await p.screenshot(opts);
  console.log('SHOT',lang,name);
  await $('.doc-focus').evaluateAll(els=>els.forEach(el=>el.classList.remove('doc-focus')));
 };
 const radio=async i=>$('.tform .seg').nth(1).locator('button').nth(i).click();
 const form=async (reverse=false,abroad=false)=>{
  await go('tunnels');
  await p.getByRole('button',{name:tr('تانل جدید','New tunnel'),exact:true}).click();
  await $('input[placeholder="uk-1"]').fill(reverse?'ir-rev':'ir-web');
  if(abroad)await $('.tform .seg').first().locator('button').nth(1).click();
  if(reverse)await radio(1);
  await $('input[placeholder^="443, 8443"]').fill(abroad?'8080':reverse?'18081:8080':'18080:8080');
  await $('.tform .cmd input').first().fill('DEMO-KEY-DO-NOT-USE');
  if(reverse===abroad)await $('.ep-row input').fill(reverse?ir+':24444':de+':24443');
  else await $('.lst-row input[type=number]').first().fill(reverse?'24444':'24443');
  await $('.win-body').evaluate(el=>el.scrollTop=0);
 };
 const win=$('.win-panel');
 const section=async(name,loc)=>{await loc.evaluate(el=>el.scrollIntoView({block:'center'}));await shot(name,win,loc)};
 await go('tunnels');
 await shot('new',null,p.getByRole('button',{name:tr('تانل جدید','New tunnel'),exact:true}));
 await form();
 await shot('direct',win,$('.ep-row'));
 await section('submit',$('.tform .form-actions .primary'));
 await $('.tform details.adv:not(.tr-help)').first().locator('summary').click();
 await section('advanced',$('.tform input[placeholder="/secret-path"]'));
 await form(false,true);await shot('listener',win,$('.lst-row').first());
 await form(true);await shot('reverse',win,$('.lst-row').first());
 await form(true,true);await shot('reverse-dial',win,$('.ep-row'));
 await form();await $('.bond select').selectOption('balance');
 for(const [i,v] of [ir,de,'192.0.2.11','198.51.100.21'].entries())await $('.bond input').nth(i).fill(v);
 await $('.bond button').last().click();
 await section('bond',$('.bond'));
 await form();await radio(3);
 await $('.mform select').first().selectOption('ir');
 await $('.mform .grid-2 > .card').nth(1).locator('.card-head button').first().click();
 for(const [i,id] of ['de','nl'].entries()){
  const row=$('.mpeer').nth(i);
  await row.locator('select').selectOption(id);
  await row.locator('input').first().fill((18080+i)+':8080');
 }
 await $('.win-body').evaluate(el=>el.scrollTop=0);await shot('multi',win,$('.mpeer').last());
 await section('multi-map',$('.mmap'));
 await form();await radio(2);
 await $('input[placeholder^="443, 8443"]').fill('18080');
 await $('.kform .row input').first().fill(ir);
 await $('.kform .cmd input').first().fill('DEMO-KEY-DO-NOT-USE');
 await $('.kpeer input').first().fill(de);
 await $('.kpeer input').nth(1).fill('de');
 await $('.kpeer input').nth(2).fill('1');
 await section('kernel',$('.kpeer').first());
 list=[tunnel];
 await go('tunnel/ir-web');
 const peer=p.getByRole('button',{name:tr('راه‌اندازی سمت مقابل','Set up the other side')});
 await shot('connected',null,peer);
 await peer.click();await $('.peer-cfg summary').click();await shot('peer',$('.card').filter({has:$('.peer-cfg')}),$('.cmd pre').first());
 await go('servers');
 await shot('servers',null,p.getByRole('button',{name:tr('افزودن سرور','Add server'),exact:true}).first());
 await p.getByRole('button',{name:tr('افزودن سرور','Add server'),exact:true}).first().click();
 await $('input[maxlength="40"]').fill('DE-2');
 await $('input[placeholder="203.0.113.10"]').fill('198.51.100.25');
 await $('.win .seg button').last().click();
 await shot('enroll',win,$('input[placeholder="203.0.113.10"]'));
 await go('topology');await $('.tp-pal-item.cable').first().click();
 await shot('palette',null,$('.tp-pal-item.cable').first());
 for (const id of ['ir','de'])await $('[data-id="'+id+'"]').dispatchEvent('pointerdown');
 await $('.win-body input[placeholder^="443, 8443"]').fill('18080:8080');
 await $('.win-body input[type=number]').first().fill('24443');
 await section('apply',$('.win-body .actions .primary').last());
 links=[{...link,bond_mode:'balance',bond_paths:pairs,carriers:4,mux_version:2,tunnel:'ir-web'}];
 for(const n of nodes.slice(0,2))n.stats={tunnels:[{name:'ir-web',carriers:4,active:'active',paths:{1:62,2:68,3:63,4:67}}]};
 await go('topology');await $('[data-path="1"] .tp-cable-core').dispatchEvent('pointerdown');
 await shot('paths',null,$('.tp-paths'));
 links=[];for(const n of nodes)delete n.stats;
 await go('benchmark');await shot('test',$('.lab'),$('.lab .primary'));
 for(const path of ['dashboard','usage','settings','doctor','audit']){await go(path);await shot(path,$('main'))}
 await p.close();
}
}finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
