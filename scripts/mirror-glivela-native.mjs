#!/usr/bin/env node
// Copy only already verified Glivela or Senlun native distributions. Never sign
// a catalog, create a release/tag, execute a distribution or contact an installed node.
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {readFileSync,lstatSync,mkdtempSync,rmSync,writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const sha256=bytes=>createHash('sha256').update(bytes).digest('hex');
const versionPattern=/^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-(?:alpha|beta|rc)\.(0|[1-9][0-9]*))?$/;
const senlunArchMap=Object.freeze(Object.assign(Object.create(null),{amd64:'x86_64',arm64:'aarch64'}));
const stagingProducts=Object.freeze(Object.assign(Object.create(null),{'glivela-native-mirror':'glivela','senlun-native-mirror':'senlun'}));

export function nativeMirrorURL(version, architecture) {
 if (!versionPattern.test(version) || !['amd64','arm64'].includes(architecture)) throw Error('Invalid Glivela distribution identity');
 return `https://downloads.petauron.com/vastora/catalog/artifacts/glivela/v${version}/glivela-${version}-linux-${architecture}.tar.gz`;
}
export function splitGlivelaMirrorURL(component, version, architecture) {
  const valid = component === "iperf3" ? /^[0-9]+\.[0-9]+(?:\.[0-9]+)?$/.test(version) : versionPattern.test(version);
  if (!["glivela-agent", "xray", "iperf3"].includes(component) || !valid || !["amd64", "arm64"].includes(architecture)) {
    throw new Error("Invalid Glivela split distribution identity");
  }
  return `https://downloads.petauron.com/releases/${component}/v${version}/${component}-v${version}-linux-${architecture}.tar.gz`;
}
export function senlunNativeMirrorURL(version, architecture) {
 const archiveArch=typeof architecture==='string'&&Object.hasOwn(senlunArchMap,architecture)?senlunArchMap[architecture]:undefined;
 if (!versionPattern.test(version) || !archiveArch) throw Error('Invalid Senlun distribution identity');
 return `https://downloads.petauron.com/vastora/catalog/artifacts/senlun/v${version}/senlun-v${version}-linux-${archiveArch}.tar.gz`;
}
export function senlunAgentMirrorURL(version, architecture) {
  if (!versionPattern.test(version) || !["amd64", "arm64"].includes(architecture)) throw new Error("Invalid independent Senlun Agent identity");
  return `https://downloads.petauron.com/releases/senlun-agent/v${version}/senlun-agent-v${version}-linux-${architecture}.tar.gz`;
}
async function verifyMirrorURL(url, digest, size, fetcher=fetch, label='Official native mirror') {
 if(!/^[a-f0-9]{64}$/.test(digest??'')||!Number.isSafeInteger(size)||size<=0||size>128*1024*1024)throw Error('Invalid native mirror inventory');
 const response=await fetcher(url,{redirect:'error',signal:AbortSignal.timeout(120000)});
 if (!response.ok || !response.body || Number(response.headers.get('content-length')??0)>128*1024*1024) throw Error(`${label} is not available`);
 const chunks=[];let count=0;
 for await(const chunk of response.body){count+=chunk.length;if(count>size)throw Error(`${label} size differs`);chunks.push(chunk);}
 const bytes=Buffer.concat(chunks);
 if(count!==size||sha256(bytes)!==digest)throw Error(`${label} digest differs`);
 return bytes;
}
export async function verifyNativeMirror(version, architecture, digest, size, fetcher=fetch) {
 return verifyMirrorURL(nativeMirrorURL(version,architecture),digest,size,fetcher,'Official Glivela mirror');
}
export async function verifySplitGlivelaMirror(component, version, architecture, digest, size, fetcher = fetch) {
  return verifyMirrorURL(splitGlivelaMirrorURL(component, version, architecture), digest, size, fetcher, "Official Glivela split mirror");
}
export async function verifySenlunNativeMirror(version, architecture, digest, size, fetcher=fetch) {
 return verifyMirrorURL(senlunNativeMirrorURL(version,architecture),digest,size,fetcher,'Official Senlun mirror');
}
export async function verifySenlunAgentMirror(version, architecture, digest, size, fetcher = fetch) {
  return verifyMirrorURL(senlunAgentMirrorURL(version, architecture), digest, size, fetcher, "Official Senlun Agent mirror");
}
export async function readDaylightMirror(version, architecture, digest, size, fetcher = fetch) {
  if (!versionPattern.test(version) || !["amd64", "arm64"].includes(architecture)) throw new Error("Invalid Daylight distribution identity");
  const url = `https://downloads.petauron.com/daylight/v${version}/daylight-v${version}-linux-${architecture}.tar.gz`;
  const bytes = await verifyMirrorURL(url, digest, size, fetcher, "Official Daylight mirror");
  return { url, bytes };
}
export async function readDaylightSplitMirror(component, version, architecture, digest, size, fetcher = fetch) {
  if (!["daylight", "caddy"].includes(component) || !versionPattern.test(version) || !["amd64", "arm64"].includes(architecture)) {
    throw new Error("Invalid Daylight split distribution identity");
  }
  const url = `https://downloads.petauron.com/releases/${component}/v${version}/${component}-v${version}-linux-${architecture}.tar.gz`;
  const bytes = await verifyMirrorURL(url, digest, size, fetcher, `Official ${component} mirror`);
  return { url, bytes };
}
export function uploadNativeMirror({directory,bucket,endpoint,expectedProduct},run=execFileSync){
 if(!directory||!lstatSync(directory).isDirectory()||lstatSync(directory).isSymbolicLink()||!/^[a-z0-9][a-z0-9.-]+$/.test(bucket??'')||!/^https:\/\/[a-z0-9]+\.r2\.cloudflarestorage\.com$/.test(endpoint??''))throw Error('Invalid native mirror destination');
 const planFile=path.join(directory,'mirror.json');if(lstatSync(planFile).isSymbolicLink()||lstatSync(planFile).size>8192)throw Error('Invalid mirror plan');
 const plan=JSON.parse(readFileSync(planFile));
 const product=plan.product??'glivela';
 if(!['glivela','senlun'].includes(product)||(expectedProduct&&product!==expectedProduct))throw Error('Invalid native mirror product');
 if(!/^[a-f0-9]{40}$/.test(plan.commit??'')||!/^[1-9][0-9]*$/.test(plan.runId??'')||!Array.isArray(plan.artifacts))throw Error('Invalid verified mirror inventory');
 const split = product === "glivela" && plan.artifacts.some(item => item.component !== undefined);
 const independentAgent = product === "senlun" && plan.independentAgent === true;
 if (independentAgent && !versionPattern.test(plan.version)) throw Error('Invalid independent Senlun Agent version');
 if (independentAgent && plan.artifacts.length === 0) return {...plan, product};
 const architectures = items => items.map(item => item.architecture).sort().join(",");
 if (split) {
  if (plan.artifacts.length !== 6) throw Error('Invalid split mirror inventory');
  for (const component of ["glivela-agent", "xray", "iperf3"]) {
   const members = plan.artifacts.filter(item => item.component === component);
   if (architectures(members) !== "amd64,arm64" || new Set(members.map(item => item.componentVersion)).size !== 1 ||
       component === "glivela-agent" && members[0].componentVersion !== plan.version) throw Error('Incomplete split mirror inventory');
  }
 } else if (architectures(plan.artifacts) !== "amd64,arm64") throw Error('Invalid verified mirror inventory');
 const urlFor = independentAgent ? senlunAgentMirrorURL : product === 'senlun' ? senlunNativeMirrorURL : nativeMirrorURL;
 const files=plan.artifacts.map(item=>{
  const url = split ? splitGlivelaMirrorURL(item.component, item.componentVersion, item.architecture) : urlFor(plan.version, item.architecture);
  const name=url.split('/').at(-1),local=path.join(directory,name),stat=lstatSync(local);
  if(!stat.isFile()||stat.isSymbolicLink()||stat.size<=0||stat.size>128*1024*1024)throw Error('Invalid native staging file');
  const raw=readFileSync(local);
  if(raw.length<=0||raw.length>128*1024*1024||item.name!==name||item.size!==raw.length||!/^[a-f0-9]{64}$/.test(item.sha256??'')||sha256(raw)!==item.sha256)throw Error('Verified native staging changed');
  return {...item,url,local,key: new URL(url).pathname.slice(1),raw,contentType:"application/gzip"};
 });
 const temporary=mkdtempSync(path.join(tmpdir(),`${product}-native-mirror-`));
 const aws=(...args)=>run('aws',['--cli-connect-timeout','10','--cli-read-timeout','60','s3api',...args,'--bucket',bucket,'--endpoint-url',endpoint,'--no-cli-pager'],{stdio:['ignore','pipe','pipe']});
 try{
  if (split || independentAgent) {
   for (const component of split ? ["glivela-agent", "xray", "iperf3"] : ["senlun-agent"]) {
    const members = files.filter(item => independentAgent || item.component === component);
    const key = members[0].key.slice(0, members[0].key.lastIndexOf("/") + 1) + "SHA256SUMS";
    const raw = Buffer.from(members.sort((a, b) => a.name.localeCompare(b.name)).map(item => `${item.sha256}  ${item.name}\n`).join(""));
    const local = path.join(temporary, `${component}-SHA256SUMS`);
    writeFileSync(local, raw, { mode: 0o600, flag: "wx" });
    files.push({key, local, raw, contentType:"text/plain"});
   }
  }
  for(const item of files){
   try{aws('put-object','--key',item.key,'--body',item.local,'--if-none-match','*','--content-type',item.contentType,'--cache-control','public,max-age=31536000,immutable');}
   catch{const existing=path.join(temporary,'existing');aws('get-object','--key',item.key,existing);if(!readFileSync(existing).equals(item.raw))throw Error('Immutable native object conflicts');}
   const verified=path.join(temporary,'verified');aws('get-object','--key',item.key,verified);if(!readFileSync(verified).equals(item.raw))throw Error('Native upload readback differs');
  }
 }finally{rmSync(temporary,{recursive:true,force:true});}
 return {...plan,product};
}
if(process.argv[1]&&fileURLToPath(import.meta.url)===path.resolve(process.argv[1])){
 try{
  const [directory,...extra]=process.argv.slice(2);
  const stagingName=path.basename(directory??'');
  const expectedProduct=Object.hasOwn(stagingProducts,stagingName)?stagingProducts[stagingName]:undefined;
  if(extra.length||path.dirname(directory??'')!==process.env.RUNNER_TEMP||!expectedProduct)throw Error('Invalid mirror staging');
  const plan=uploadNativeMirror({directory,bucket:process.env.R2_BUCKET_NAME,endpoint:process.env.R2_ENDPOINT,expectedProduct});
  const verify = plan.independentAgent ? verifySenlunAgentMirror : plan.product === 'senlun' ? verifySenlunNativeMirror : verifyNativeMirror;
  for (const item of plan.artifacts) {
    if (plan.product === "glivela" && item.component) {
      await verifySplitGlivelaMirror(item.component, item.componentVersion, item.architecture, item.sha256, item.size);
    } else {
      await verify(plan.version, item.architecture, item.sha256, item.size);
    }
  }
  console.log(`Verified official ${plan.product} ${plan.version} native delivery from ${plan.commit}; checked ${plan.artifacts.length} release archives.`);
 }catch{console.error('Native mirror not confirmed; keep original source/version and retry, never overwrite.');process.exitCode=1;}
}
