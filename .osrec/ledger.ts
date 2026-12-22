
const p="std/os/testdata/mutants.json";let s=await Bun.file(p).text();
const K="std/os:law:recordedHost.AgreesWithRecordedGo under onRecordedHost";
const add=(name:string,old:string)=>{const i=s.indexOf('"name": "'+name+'"');const j=s.indexOf('"killers": [',i);const o='        "'+old+'"\n';const k=s.indexOf(o,j);if(i<0||k<0)throw name;s=s.slice(0,k)+'        "'+old+'",\n        "'+K+'"\n'+s.slice(k+o.length)};
add("os-home-body-ignores-home","std/os:law:SelfAgreesWithGo");
add("gapos-host-getwd-fixed","std/os:law:osHostGetwd.GetwdAgreesWithGo under onTestHostGetwd");
const origin="wf10 STD-OS-HOLDS-A-RECORDED-CORPUS-OF-GOS-ANSWERS r1";
const rows=[
["os-recorded-errno-text","errno.ergo","linuxErrnoText",'\t\t"no such file or directory"\n','\t\t"no such file"\n',"ErrnoText is Go's text of the errno (law AgreesWithRecordedGo; on the native route ErrnoTextIsGos compares the table with itself)."],
["os-recorded-environ-last-entry-wins","os.ergo","environOf",'\t\tif env.Get(name) == option.None {\n','\t\tif true {\n',"Environ gives a name's first entry when the process was started with two, as Go's syscall does (law AgreesWithRecordedGo; a test process has no such pair)."],
["os-recorded-getwd-any-pwd","os.ergo","getwdWith",'\t\tif pe == 0 && dev == dotDev && ino == dotIno {\n','\t\tif pe == 0 {\n',"Getwd is $PWD only when it names the working directory, as Go's os.Getwd (law AgreesWithRecordedGo; a test process's $PWD always does)."],
].map(([name,f,decl,from,to,rule])=>({name,origin,file:"std/os/"+f,decl,from,to,rule,killers:[K]}));
const tail="\n    }\n  ]\n}\n";if(!s.endsWith(tail))throw "tail";
s=s.slice(0,-"\n  ]\n}\n".length)+",\n"+rows.map(r=>JSON.stringify(r,null,2).split("\n").map(l=>"    "+l).join("\n")).join(",\n")+"\n  ]\n}\n";
JSON.parse(s);await Bun.write(p,s);