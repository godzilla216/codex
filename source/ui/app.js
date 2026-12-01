"use strict";
const el = id => document.getElementById(id);
const board = el("board");
const files = "abcdefgh";
const glyphs = {p:"♟",n:"♞",b:"♝",r:"♜",q:"♛",k:"♚"};
const names = {p:"pawn",n:"knight",b:"bishop",r:"rook",q:"queen",k:"king"};
let moves = [], initial = "", game, selection, flipped = false, busy = false, generation = 0, controller, report;
let side = "w";
const tiles = [];
for (let i=0; i<64; i++) {
  const tile = document.createElement("button");
  tile.type = "button";
  tile.addEventListener("click", () => select(tile.dataset.square));
  tile.addEventListener("keydown", event => {
    const delta = {ArrowUp:-8, ArrowDown:8, ArrowLeft:-1, ArrowRight:1}[event.key];
    if (delta === undefined) return;
    if ((delta === -1 && i%8 === 0) || (delta === 1 && i%8 === 7)) return;
    const target = tiles[i+delta];
    if (target) { event.preventDefault(); target.focus(); }
  });
  tiles.push(tile);
  board.append(tile);
}
function position() {
  if (!game) return {};
  const result = {};
  game.FEN.split(" ")[0].split("/").forEach((row,r) => {
    let f=0;
    for (const c of row) {
      if (c >= "1" && c <= "8") f += Number(c);
      else result[files[f++]+(8-r)] = c;
    }
  });
  return result;
}
const turn = () => game?.FEN.split(" ")[1];
const isBot = () => side !== "local" && turn() !== side;
function render() {
  const pieces = position();
  const targets = new Set((game?.Legal ?? []).filter(m => m.startsWith(selection ?? "-")).map(m => m.slice(2,4)));
  const last = moves.at(-1) ?? "";
  for (let i=0;i<64;i++) {
    const row = Math.floor(i/8), column = i%8;
    const f = flipped ? 7-column : column, rank = flipped ? row+1 : 8-row;
    const sq = files[f]+rank, c = pieces[sq], tile = tiles[i];
    tile.dataset.square = sq;
    tile.className = "square";
    tile.classList.toggle("dark", (f+rank)%2===1);
    tile.classList.toggle("last", sq===last.slice(0,2) || sq===last.slice(2,4));
    tile.classList.toggle("selected", sq===selection);
    tile.classList.toggle("target", targets.has(sq));
    tile.classList.toggle("capture", targets.has(sq) && Boolean(c));
    tile.setAttribute("aria-label", c ? sq+" "+(c===c.toUpperCase()?"white ":"black ")+names[c.toLowerCase()] : sq+" empty");
    tile.replaceChildren();
    if (c) {
      const piece=document.createElement("span");
      piece.className="piece "+(c===c.toUpperCase()?"white":"black");
      piece.textContent=glyphs[c.toLowerCase()];
      piece.setAttribute("aria-hidden","true");
      tile.append(piece);
    }
    for (const [show, cls, text] of [[column===0,"rank",rank],[row===7,"file",files[f]]]) {
      if (!show) continue;
      const coord=document.createElement("span");
      coord.className="coord "+cls;
      coord.textContent=text;
      coord.setAttribute("aria-hidden","true");
      tile.append(coord);
    }
  }
  for (const [row,color] of [["top",flipped?"w":"b"],["bottom",flipped?"b":"w"]]) {
    const name = color==="w"?"White":"Black";
    el(row+"-player").textContent = name+" · "+(side==="local"?"Local player":side===color?"You":"Rookline");
    el(row+"-disc").classList.toggle("white",color==="w");
  }
  el("mode").textContent=side==="local"?"LOCAL PLAY":"VS ENGINE";
  el("status").textContent=busy?(game && isBot()?"Rookline is thinking…":"Updating board…"):game?.Status ?? "Loading board…";
  el("undo").disabled=moves.length===0 || (moves.length===1 && side!=="local" && (initial.split(" ")[1]??"w")!==side);
  el("copy").disabled=moves.length===0;
  el("copyfen").disabled=!game;
  el("speed").disabled=side==="local";
  const list=el("moves");
  list.replaceChildren();
  const first=initial.split(" ")[1]==="b"?1:0, full=Number(initial.split(" ")[5])||1;
  for(let ply=0;ply<moves.length+first;ply+=2) {
    const li=document.createElement("li");
    for (const value of [full+ply/2+".",moves[ply-first]??"—",moves[ply+1-first]??""]) {
      const item=document.createElement("span");
      item.textContent=value;
      li.append(item);
    }
    list.append(li);
  }
  list.scrollTop=list.scrollHeight;
  el("empty").hidden=moves.length>0;
  const box=el("search");
  box.hidden=!report;
  if (report) {
    const score=report.Score, mate=Math.abs(score)>29904;
    const evaluation=mate ? "Mate in "+Math.ceil((30000-Math.abs(score))/2) : (score>=0?"+":"")+(score/100).toFixed(2);
    box.textContent="Depth "+report.Depth+" · "+evaluation+" for Rookline · "+report.Nodes.toLocaleString()+" nodes"+(report.PV?" · "+report.PV.join(" "):"");
  }
}
async function request(fen, line, think, signal) {
  const response=await fetch("/api/game",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({FEN:fen,Moves:line,Think:think}),signal});
  if(!response.ok) throw new Error((await response.text()).trim());
  return response.json();
}
async function update(fen=initial,line=moves) {
  const token=++generation;
  controller?.abort();
  controller=new AbortController();
  const signal=controller.signal;
  selection=null;busy=true;render();
  try {
    const state=await request(fen,line,0,signal);
    if (token!==generation) return;
    initial=fen;moves=[...line];game=state;
    if (game.Legal?.length && isBot()) {
      render();
      const result=await request(initial,moves,Number(el("speed").value),signal);
      if (token!==generation) return;
      if(result.Last) { moves.push(result.Last); report=result; }
      game=result;
    }
    busy=false;render();
  } catch(error) {
    if(token!==generation) return;
    busy=false;render();
    el("status").textContent="Could not update the game. "+error.message;
  }
}
function select(sq) {
  if (busy || !game?.Legal?.length || isBot()) return;
  if (sq===selection) {selection=null;render();return;}
  const options=game.Legal.filter(m=>m.startsWith((selection??"-")+sq));
  if (options.length===1) {update(initial,[...moves,options[0]]);return;}
  if (options.length>1) {
    const dialog=el("promote"), choices=el("choices");
    choices.replaceChildren();dialog.returnValue="";
    for (const m of options) {
      const button=document.createElement("button");
      button.className="plain"; button.value=m;
      button.textContent=glyphs[m[4]];button.setAttribute("aria-label",names[m[4]]);
      choices.append(button);
    }
    dialog.showModal();
    dialog.addEventListener("close",()=>{if(dialog.returnValue)update(initial,[...moves,dialog.returnValue]);},{once:true});
    return;
  }
  selection=game.Legal.some(m=>m.startsWith(sq))?sq:null;
  render();
}
el("flip").onclick=()=>{flipped=!flipped;render();};
function start(fen="") {
  side=el("side").value;
  flipped=side==="b";
  report=null;
  update(fen,[]);
}
el("new").onclick=()=>start();
el("side").onchange=()=>start();
el("undo").onclick=()=>{
  if (el("undo").disabled) return;
  const first=initial.split(" ")[1]??"w";
  let cutoff=moves.length-1;
  if (side!=="local" && cutoff>0 && (cutoff%2===0?first:(first==="w"?"b":"w"))!==side) cutoff--;
  report=null;
  update(initial,moves.slice(0,cutoff));
};
el("load").onclick=()=>start(el("fen").value.trim());
async function copy(id,value) {
  try {await navigator.clipboard.writeText(value);}
  catch {window.prompt("Copy this text",value);return;}
  const button=el(id), old=button.textContent;
  button.textContent="Copied";
  setTimeout(()=>{button.textContent=old;},800);
}
el("copy").onclick=()=>copy("copy",moves.join(" "));
el("copyfen").onclick=()=>{if(game){el("fen").value=game.FEN;copy("copyfen",game.FEN);}};
start();
