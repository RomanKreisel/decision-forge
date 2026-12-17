import { execFileSync, execSync, spawn } from 'node:child_process';
import { mkdtempSync, rmSync, readFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { chromium } from '@playwright/test';

const root = path.resolve('..', '..');
const dfcli = path.join(root, 'dfcli.exe');
const projectDir = mkdtempSync(path.join('C:/Users/mail/AppData/Local/Temp/opencode', 'df-h3p-'));
const port = 4399;
const base = `http://127.0.0.1:${port}`;
const chromePath = chromium.executablePath();
function run(args) { execFileSync(dfcli, args, { cwd: projectDir, stdio: 'pipe', windowsHide: true }); }
function wait(ms){ return new Promise(r=>setTimeout(r,ms)); }
let server;
const out={smoke:{}, lighthouse:{}, consoleErrors:[], notes:[]};
try {
  run(['init']);
  for(const t of ['Alpha Decision','Beta Decision','Gamma Decision']) run(['adr','create','-t',t,'-T','Default ADR template','--no-edit','--no-lint']);
  server = spawn(dfcli, ['web','--no-browser','-p',String(port)], {cwd:projectDir,stdio:'pipe',windowsHide:true});
  let up=false; for(let i=0;i<120&&!up;i++){try{const r=await fetch(base+'/api/health'); if(r.ok)up=true;}catch{} if(!up) await wait(300);}
  if(!up) throw new Error('server not up on 4399');
  out.smoke.server='dfcli web --no-browser --port 4399 (temp initialized project, 3 seeded ADRs)';

  const browser = await chromium.launch();
  const context = await browser.newContext({ viewport:{width:1280,height:800}, locale:'en-US', colorScheme:'light' });
  await context.addInitScript(() => { try{sessionStorage.setItem('df.intro.seen','1')}catch{} });
  const page = await context.newPage();
  page.on('console', m => { if(m.type()==='error') out.consoleErrors.push(m.text()); });
  page.on('pageerror', e => out.consoleErrors.push(String(e)));

  await page.goto(base+'/', {waitUntil:'networkidle'});
  await page.waitForSelector('h1, .row-link', {timeout:20000});
  out.smoke.list = {
    url: page.url(),
    h1: (await page.locator('h1').first().textContent().catch(()=>''))?.trim(),
    rows: await page.locator('.row-link').count(),
    hasMain: await page.locator('main#main-content').count(),
    hasSkip: await page.locator('.df-skip-link').count(),
  };
  // appearance: dark, German, back to light/English
  const ap = page.locator('.appearance-button').first();
  await ap.click({timeout:10000});
  await page.getByRole('menuitem',{name:/Dark/i}).click({timeout:5000}); await wait(400);
  out.smoke.dark = await page.evaluate(()=>({theme:document.documentElement.getAttribute('data-df-theme'), colorScheme:document.documentElement.style.colorScheme||getComputedStyle(document.documentElement).colorScheme}));
  await ap.click({timeout:5000});
  await page.getByRole('menuitem',{name:/Deutsch|German/i}).click({timeout:5000}); await wait(500);
  out.smoke.langDe = await page.evaluate(()=>document.documentElement.lang);
  // settings (German still ok, but verify)
  await page.goto(base+'/settings', {waitUntil:'networkidle'});
  await page.waitForSelector('.app-version, #adrDir', {timeout:20000});
  out.smoke.settings = {
    url: page.url(),
    versionText: (await page.locator('.app-version').textContent().catch(()=>''))?.trim(),
    hasAdrDir: await page.locator('#adrDir').count()>0,
    hasMain: await page.locator('main#main-content').count(),
    heading: (await page.locator('h1,h2').first().textContent().catch(()=>''))?.trim(),
  };
  // switch back to English/light for clarity
  await ap.click({timeout:5000});
  await page.getByRole('menuitem',{name:/English|Englisch/i}).click({timeout:5000}); await wait(300);
  await ap.click({timeout:5000});
  await page.getByRole('menuitem',{name:/Light|Hell/i}).click({timeout:5000}).catch(async()=>{ await page.keyboard.press('Escape'); });
  await wait(300);
  out.smoke.backToEn = await page.evaluate(()=>document.documentElement.lang);

  // create/edit ADR
  await page.goto(base+'/', {waitUntil:'networkidle'});
  await page.waitForSelector('.row-link', {timeout:20000});
  await page.locator('.row-link').first().click();
  await page.waitForURL(/\/edit\//,{timeout:20000});
  out.smoke.edit = { path: new URL(page.url()).pathname, hasTitle: await page.locator('textarea, input, [contenteditable], .toastui-editor-defaultUI').count()>0 };
  await page.goto(base+'/edit/new',{waitUntil:'networkidle'});
  await wait(1500);
  out.smoke.create = { path: new URL(page.url()).pathname, hasTitle: await page.locator('textarea, input, [contenteditable], .toastui-editor-defaultUI').count()>0 };

  await browser.close();
  out.consoleErrors = out.consoleErrors.filter(e=>!/favicon/i.test(e));

  // Lighthouse accessibility on / and /settings
  const lhTmp = path.join(projectDir,'lh'); mkdirSync(lhTmp,{recursive:true});
  const flags = `--chrome-flags="--headless=new --no-sandbox --disable-gpu" --output=json --quiet --only-categories=accessibility`;
  const env = {...process.env, CHROME_PATH: chromePath};
  for (const [name,urlPath] of [['list','/'],['settings','/settings']]){
    const outPath = path.join(lhTmp, `${name}.json`);
    try {
      execSync(`npx --yes lighthouse "${base}${urlPath}" ${flags} --output-path="${outPath}"`, {cwd:root, env, stdio:'pipe', timeout:300000, windowsHide:true});
      const r = JSON.parse(readFileSync(outPath,'utf8'));
      const a=r.audits||{}; const c=r.categories||{};
      const keys=['color-contrast','landmark-one-main','html-has-lang','bypass','label','button-name','link-name','document-title','aria-allowed-attr'];
      const audits={};
      for(const k of keys) if(a[k]) audits[k]={score:a[k].score, title:a[k].title, failing:(a[k].details?.items||[]).length};
      out.lighthouse[name]={url: r.finalDisplayedUrl || (base+urlPath), accessibility: c.accessibility?.score, audits};
      for(const k of ['color-contrast','landmark-one-main']) if(a[k] && a[k].score!==1 && a[k].score!==null){
        out.lighthouse[name][k+'_items']=(a[k].details?.items||[]).slice(0,5).map(x=>({snippet:(x.node?.snippet||'').slice(0,140), explanation:(x.node?.explanation||'').slice(0,180)}));
      }
    } catch(e){ out.lighthouse[name]={error:String(e?.stderr||e?.message||e).slice(0,600)}; }
  }
} catch(e){
  out.fatal = String(e?.stack||e);
} finally {
  try{server?.kill();}catch{}
  try{rmSync(projectDir,{recursive:true,force:true});}catch{}
}
console.log(JSON.stringify(out,null,2));
