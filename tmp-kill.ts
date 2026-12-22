// Hand kills: apply one row, run its killer under a deadline, restore.
import fs from "node:fs"; import {spawnSync} from "node:child_process";
const run=(ledger:string,want:RegExp,cmd:(r:any)=>[string,string[],string])=>{
 const j=JSON.parse(fs.readFileSync(ledger,"utf8")); const all=j.mutants??j.rows??Object.values(j).find(Array.isArray);
 for(const r of all.filter((r:any)=>want.test(r.name))){
  const [c,a,cwd]=cmd(r); const go=()=>spawnSync("timeout",["-k","5","200",c,...a],{encoding:"utf8",cwd,maxBuffer:1<<28});
  const src=fs.readFileSync(r.file,"utf8"); if(src.split(r.from).length!==2){console.log("NOAPPLY",r.name);continue}
  const u=go(); fs.writeFileSync(r.file,src.replace(r.from,()=>r.to)); const t0=Date.now(); const p=go(); fs.writeFileSync(r.file,src);
  const out=(p.stdout+p.stderr).split("\n").filter(l=>/check failed|fatal|ERROR|FAIL|fail|not hold|counterexample|summary|REFUSED/i.test(l)).slice(0,6).join(" | ");
  console.log(p.status===0?"SURVIVED":"KILLED",r.name,"unmutated",u.status,"mutated",p.status,Math.round((Date.now()-t0)/1000)+"s",out.slice(0,700));
  if(u.status!==0) console.log("  UNMUTATED",(u.stdout+u.stderr).split("\n").slice(-8).join(" | ").slice(0,800));
 }};
run("compiler/nativert/testdata/mutants.json",/^nativert-actor-(end-hooks-after-the-drop-loop)$/,r=>["make",["-C","compiler/nativert",r.killers[0].split(":").pop()],"."]);

console.log("KBH-END");
