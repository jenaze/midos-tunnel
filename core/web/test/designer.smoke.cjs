// Optional Chrome integration test using mock servers. From core/web run npm ci && npm run build.
// Serve ../panelweb on 127.0.0.1:49192, then run this script with playwright-core available.
// Tested with playwright-core 1.55.0 and Google Chrome. No server credentials are needed.
const { chromium } = require('playwright-core');
const assert = require('node:assert/strict');
(async()=>{
  const browser=await chromium.launch({channel:'chrome',headless:true});
  try {
    const page=await browser.newPage({viewport:{width:1500,height:960}});
    page.setDefaultTimeout(9000);
    page.on('pageerror', e=>console.error('UI Error',e));
    let saved;
    const nodes=['iran','kharej'].map((kind,i)=>({kind,label:kind,role:kind,ip:'192.0.2.'+(i+1),id:kind,x:200*i-100,y:0,state:'ready'}));
    const data={nodes,links:[],self_role:'none'};
    await page.route('**/api/**',async route=>{
      const req=route.request(), key=new URL(req.url()).pathname;
      if(key==='/api/topology' && req.method()==='PUT') saved=req.postDataJSON();
      const json={'/api/session':{hostname:'test'},'/api/fleet':data,'/api/topology':{topology:data},'/api/tunnels':[],'/api/protocol-probe':{rtt:12,upload:33,download:44}}[key]||{};
      await route.fulfill({json});
    });
    await page.goto('http://127.0.0.1:49192/#/topology');
    await page.locator('.tp-pal-item.cable').filter({hasText:'Multi-IP'}).click();
    for(const n of nodes) await page.locator('[data-id="'+n.id+'"]').dispatchEvent('pointerdown');
    await page.locator('.bond').waitFor();
    assert.equal(await page.locator('.bond input').first().inputValue(),'192.0.2.1');
    await page.locator('.bond input').nth(2).fill('192.0.2.3');
    await page.locator('.bond input').nth(3).fill('192.0.2.4');
    await page.locator('.bond button').filter({hasText:'Generate all'}).click();
    await page.waitForFunction(()=>document.querySelectorAll('[data-path]').length===4);
    await page.locator('.lang-switch').click();
    await page.getByText('باندینگ چند IP · TCP',{exact:true}).waitFor();
    await page.waitForTimeout(800);
    assert.equal(saved.links[0].bond_paths.length,4);
    assert.equal(saved.links[0].bond_mode,'balance');
    console.log('PASS SVG, language and saved 4 paths');
    await page.locator('a[href*="benchmark?"]').click();
    await page.locator('.lab').waitFor();
    await page.locator('.lab .primary').click();
    await page.locator('.lab article').waitFor();
    await page.locator('.lang-switch').click();
    await page.getByText('Final report',{exact:false}).first().waitFor();
    assert(!/[؀-ۿ]/.test(await page.locator('.lab').innerText()));
    assert.equal(await page.locator('.lab tbody tr').count(),15);
    console.log('PASS English and Persian report');
  } finally {await browser.close()}
})().catch(e=>{ console.error(e);process.exit(1) });
