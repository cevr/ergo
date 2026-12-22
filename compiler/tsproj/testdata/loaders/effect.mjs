// A stand-in for the npm package effect, which no test host installs: each
// Schema member records its name and its arguments, so a loaded contract
// prints as the schema tree its projection built.
const node = (name, args) => new Proxy(function () {}, {
  get: (_, key) => key === "toJSON" ? () => args ? { [name]: args } : name
    : typeof key === "symbol" ? undefined
    : node(`${args ? JSON.stringify({ [name]: args }) + "." : name + "."}${key}`),
  apply: (_, _self, args) => node(name, args),
})

export const Schema = new Proxy({}, { get: (_, key) => node(String(key)) })
export const Rpc = Schema
export const RpcGroup = Schema
