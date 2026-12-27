import { logo, rect } from './svg.mjs';
import { monthlyMomentum, streaks } from './metrics.mjs';

// A 360-unit canvas keeps the type near its intended size on a phone.
export function compactCard(c, id, card, config, data, recent, portrait, sample) {
  const { text, p } = c;
  const { name, username } = config;
  const w = 360;
  if (id === 'header') {
    const photo = `<image x="12" y="12" width="164" height="160" preserveAspectRatio="xMidYMid meet" href="data:image/jpeg;base64,${portrait}"/>`;
    const body = photo + rect(188,28,1,128,p.border) +
      text(201,94,name,Math.min(57,Math.floor(226/name.length)),p.ink) +
      text(202,125,'@'+username,16,p.muted) +
      text(202,151,config.location+' · UTC+3',14,p.muted);
    return {w,h:184,alt:card.alt,body};
  }
  if (id === 'stack') {
    const body = text(18,35,'Tech stack',22) + config.stack.map((tool,i)=>{
      const x = 18 + i%3*110, y = 56 + Math.floor(i/3)*78;
      return rect(x,y,103,70,p.surface,8) + logo(tool,x+38,y+9,27,p.ink) +
        text(x+51,y+57,tool,15,p.ink,'middle');
    }).join('');
    return {w,h:66+Math.ceil(config.stack.length/3)*78,alt:card.alt,body};
  }
  let title, rows;
  switch (id) {
    case 'vibe':
      title = 'Space & vibe';
      rows = config.vibe.items.map(item=>[item.label,item.value]);
      break;
    case 'mindset':
      title = 'How I roll';
      rows = config.mindset.map(rule=>['',rule]);
      break;
    case 'about':
      title = 'Recent commits';
      rows = recent.length ? recent.map(item=>[item.sha.slice(0,7)+' · '+item.repo,item.message]) : [['','No public commits yet.']];
      break;
    case 'rhythm': {
      const m = monthlyMomentum(data.days,12);
      title = 'Coding rhythm';
      rows = [['Active days',m.activeDays+' / '+m.totalDays],['Per active day',String(m.avgPerActive)],['Peak month',m.peak.label+' · '+m.peak.count]];
      break;
    }
    case 'spotlight':
      title = 'Pull requests';
      rows = data.pulls?.length ? data.pulls.slice(0,4).map(pr=>[pr.repo+' #'+pr.number,pr.title]) : [['','No recent open or merged pull requests.']];
      break;
    case 'streak': {
      const s = streaks(data.days);
      title = 'Contributions';
      rows = [['Total',String(data.totalContributions ?? s.total)],['Current streak',s.current.count+' days'],['Longest streak',s.longest.count+' days']];
      break;
    }
    case 'projects':
      title = 'Current projects'; rows = []; break;
    case 'footer':
      title = 'Everything up-to-date'; rows = [['© '+config.name,config.vibe.tagline]]; break;
    default: {
      const match = /^project-(\d+)$/.exec(id);
      if (!match) return null;
      const item = config.projects[Number(match[1])-1];
      title = item.name;
      rows = [[item.badge,item.description],['Stack',item.stack],['Status',item.status]];
    }
  }
  let body = text(18,35,title,22), y = 49;
  if (sample && ['streak','spotlight','rhythm'].includes(id)) rows.unshift(['','Sample data']);
  function paragraph(value,size,color) {
    // JetBrains Mono advances by 0.6 em. Wrap long repo names as well as prose.
    const columns = Math.floor(322/(size*.61));
    let line = '';
    function emit() { y += size+5; body += text(18,y,line,size,color); line=''; }
    for (let word of String(value).trim().split(/\s+/u)) {
      if (line && [...(line+' '+word)].length>columns) emit();
      let chars = [...word];
      while (chars.length>columns) { line=chars.splice(0,columns).join(''); emit(); }
      line += (line?' ':'')+chars.join('');
    }
    if (line) emit();
  }
  for (const [label,value] of rows) {
    body += rect(18,y,324,1,p.border);
    if (label) paragraph(label,14,p.muted);
    paragraph(value,17,p.ink);
    y += 13;
  }
  return {w,h:y+6,alt:card.alt,body};
}
