import assert from 'node:assert/strict';
import { readFile, readdir } from 'node:fs/promises';
import { DOMParser } from '@xmldom/xmldom';
import sharp from 'sharp';

const read = path => readFile(new URL(path,import.meta.url),'utf8');
const files = (await readdir(new URL('cards/',import.meta.url))).filter(f=>f.endsWith('.svg'));
const readme = await read('../README.md');
const config = JSON.parse(await read('config.json'));
const expectedLinks = [config.portfolio];
for (const item of config.projects) {
  expectedLinks.push(...[item.actions.find(a=>a.url)?.url,...item.actions.map(a=>a.url)].filter(Boolean));
}
for (const link of config.links) assert.ok(readme.includes(`<a href="${link.url}">${link.name}</a>`));
assert.deepEqual([...readme.matchAll(/<a href="([^"]+)"><picture>/g)].map(m=>m[1].replaceAll('&amp;','&')),expectedLinks);
const compactSources = [...readme.matchAll(/<source media="\(max-width: 700px\)" srcset="profile\/cards\/([\w-]+)-compact.svg">/g)];
for (const [,id] of compactSources) {
  const svg = await read('cards/'+id+'-compact.svg');
  assert.match(svg,/viewBox="0 0 360 \d+"/);
  assert.doesNotMatch(svg,/profile-mono/);
  const raster = await sharp(Buffer.from(svg)).resize({width:320}).png().toBuffer();
  assert.ok(raster.length>200,id);
}
const desktop = readme.replace(/<source media="\(max-width: 700px\)"[^>]+>/g,'');
const pictures = [...desktop.matchAll(/<picture><source media="\(prefers-color-scheme: dark\)" srcset="profile\/cards\/([\w-]+)-dark.svg"><img(?: align="top")? width="(\d+%?)" src="profile\/cards\/\1-light.svg" alt="([^"]+)"><\/picture>/g)];
const expectedCards=11+(config.projects.length ? 1+3*config.projects.length : 0);
assert.equal(pictures.length,expectedCards,'Each image needs both themes and alt text');
assert.deepEqual(files.sort(),pictures.flatMap(([,id])=>[id+'-dark.svg',id+'-light.svg']).concat(compactSources.map(([,id])=>id+'-compact.svg')).sort());

const safeUrls = ['url(#name-cells)','url(#white-glint)','url(#header-clip)','url(#amber-glow)','url(#window-clip)','url(#lamp-cone)','url(#project-logo)'];
const samples = [];
for (const [,id,width] of pictures) {
  const isProject = /^project-\d+$/.test(id);
  const projectIndex = isProject ? Number(id.split('-')[1])-1 : -1;
  const isAction = id.includes('-action-');
  const isHalf = ['stats','languages','vibe','mindset'].includes(id);
  const size = isAction ? 640 : isHalf ? 630 : id.startsWith('link-') ? 300 : 1280;
  const expectedWidth = isAction ? '49%' : isHalf ? '390' : id.startsWith('link-') ? '180' : '100%';
  assert.equal(width,expectedWidth,id+' width');
  for (const theme of ['light','dark']) {
    const file = id+'-'+theme+'.svg';
    const svg = await read('cards/'+file);
    const doc = new DOMParser({onError(level,message){throw new Error(file+' '+level+' '+message)}})
      .parseFromString(svg,'image/svg+xml');
    const root = doc.documentElement;
    assert.equal(root.namespaceURI,'http://www.w3.org/2000/svg',file);
    assert.equal(root.localName,'svg',file);
    assert.equal(+root.getAttribute('width'),size,file);
    if (id==='header') assert.equal(root.getAttribute('height'),'440');
    assert.match(svg,/data:font\/woff2;base64,d09GMg/,file);
    assert.match(svg,/@keyframes .*?{/s,file);
    assert.match(svg,/prefers-reduced-motion:reduce.*animation:none/,file);
    assert.doesNotMatch(svg,/profile-mono/,file);
    let sanitized = svg;
    for (const safe of safeUrls) sanitized = sanitized.replaceAll(safe,'');
    const images = Array.from(doc.getElementsByTagName('image'));
    assert.equal(images.length,isProject || id==='header'?1:0,file);
    if (id==='header') {
      const src = images[0].getAttribute('href');
      assert.equal(src,'data:image/jpeg;base64,'+await readFile(new URL('portrait.jpg',import.meta.url),'base64'));
      sanitized = sanitized.replace(`href="${src}"`,'');
      assert.ok(doc.getElementById('name-glint') && svg.includes('@keyframes white-sweep'),file);
      assert.equal(doc.getElementById('white-glint')?.getElementsByTagName('stop')[2].getAttribute('stop-color'),'#FFFFFF');
    }
    if (isProject) {
      const src = images[0].getAttribute('href');
      assert.match(src,/^data:image\/png;base64,[A-Za-z0-9+/]+=*$/,file);
      const meta = await sharp(Buffer.from(src.split(',')[1],'base64')).metadata();
      assert.equal(meta.format,'png');
      const item=config.projects[projectIndex];
      const bytes=await readFile(new URL('logos/'+item.logo,import.meta.url));
      assert.equal(src.split(',')[1],bytes.toString('base64'),file);
      for(const detail of [item.name,item.badge,item.role,item.stack,item.status]) {
        assert.ok(root.getElementsByTagName('title')[0].textContent.includes(detail),file+' missing '+detail);
      }
      sanitized = sanitized.replace(`href="${src}"`,'');
    }
    assert.doesNotMatch(sanitized,/<(?:script|a|foreignObject|animate|set)\b|(?:\s|:)(?:href|on\w+)\s*=|:hover|@import|url\((?!data:font)/i,file);
    const labels = Array.from(doc.getElementsByTagName('text'),el=>el.textContent);
    if (id==='about') {
      assert.ok(!labels.some(label=>label.includes('NIGHT SIGNAL')),file);
    }
    if (id==='rhythm') {
      assert.equal(Array.from(doc.getElementsByTagName('rect')).filter(element=>element.hasAttribute('data-hour')).length,24,file);
      assert.ok(labels.some(label=>label.startsWith('COMMIT HOURS · UTC+3 ·')),file);
    }
    if (id==='spotlight') assert.ok(labels.includes('Open source & PR spotlight'),file);
    if (labels.includes('Sample data')) samples.push(file);
    const raster = await sharp(Buffer.from(svg)).resize({width:250}).png().toBuffer();
    assert.ok(raster.length>200,file);
  }
}
const sampleNames = (config.languageFocus?['rhythm','spotlight','stats','streak']:['languages','rhythm','spotlight','stats','streak'])
  .flatMap(id=>['dark','light'].map(t=>id+'-'+t+'.svg'));
if (samples.length || readme.includes('Sample data')) assert.deepEqual(samples.sort(),sampleNames.sort());
console.log(`Verified ${files.length} standalone SVGs, ${pictures.length} theme pairs and ${expectedLinks.length} linked cards. ${samples.length} SVGs show Sample data.`);
