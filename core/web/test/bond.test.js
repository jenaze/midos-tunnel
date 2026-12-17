import test from 'node:test';
import assert from 'node:assert/strict';
import { bondSettings, bondError, pathRows } from '../src/lib/bond.js';
import strings from '../src/i18n/en/bonding.js';

const pair = {iran:'192.0.2.1', abroad:'198.51.100.1'};
const link = {kind:'direct',a:'ir',b:'ab',tunnel:'demo',bond_mode:'balance',bond_paths:[pair,{...pair,iran:'192.0.2.2'}]};
test('preserve ordered paths and mux settings for direct and reverse links', () => {
  for (const reverse of [true,false]) {
    const saved=bondSettings({...link,reverse});
    assert.deepEqual(saved,{bond_mode:'balance',bond_paths:link.bond_paths,carriers:2,mux_version:2});
    assert.notEqual(saved.bond_paths[0],pair);
    assert.equal(bondError(link),'');
  }
  assert.deepEqual(bondSettings({...link,kind:'kernel'}),{});
  assert.deepEqual(bondSettings({...link,transport:'icmp'}),{});
  for (const paths of [[pair],[pair,pair],[pair,{...pair,iran:'300.1.1.1'}]]) {
    assert.ok(strings[bondError({...link,bond_paths:paths})]);
  }
});
test('distinguish unavailable data, a single report, both ends and a missing path',()=>{
  const report=paths=>({stats:{tunnels:[{name:'demo',paths}]}});
  const rows=nodes=>pathRows(link,nodes);
  assert.equal(rows({})[0].status,'unknown');
  assert.equal(rows({ir:report({1:0})})[0].status,'partial');
  const actual=rows({ir:report({1:0}),ab:report({1:27})});
  assert.equal(actual[0].status,'up');
  assert.equal(actual[0].rtt,27);
  assert.equal(actual[1].status,'down');
});
test('English text preserves all placeholders',()=>{
  const tokens=s=>(s.match(/\{\w+\}/g)||[]).sort();
  for (const [key,value] of Object.entries(strings)) {
    assert.ok(value && !/[؀-ۿ]/.test(value), key);
    assert.deepEqual(tokens(value),tokens(key),key);
  }
});
