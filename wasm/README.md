# Luanti wasm runtime

Embedded luanti wasm client for the "Edit Online" page (`public/src/components/pages/SchemaEditOnline.vue`, glue code in `public/src/util/luanti_wasm.ts`), served under `/wasm/runtime/`.

* Luanti 5.17.0, build `347a7bd6fc7a` of [luanti-wasm](https://github.com/paradust7/luanti-wasm) (copied from the `luanti-wasm-playground` project, `html/5.17.0/347a7bd6fc7a`)
* `luanti.js`, `luanti.wasm`: stored gzip-compressed (`*.gz`), served with `Content-Encoding: gzip` or decompressed for clients without gzip support
* `worker.js`: pthread worker
* `packs/base.pack`, `packs/certs.pack`: base filesystem and CA certificates (zstd compressed tar)

Luanti is licensed under the LGPL-2.1-or-later, see https://github.com/luanti-org/luanti

## Updating

```sh
R=<release dir of a luanti-wasm build>
cp $R/worker.js wasm/runtime/
gzip -9 -n -c $R/luanti.js > wasm/runtime/luanti.js.gz
gzip -9 -n -c $R/luanti.wasm > wasm/runtime/luanti.wasm.gz
cp $R/packs/base.pack $R/packs/certs.pack wasm/runtime/packs/
```

Check the glue code against the `custom` example and `launcher.js` of the playground for api changes (since 5.17.0 `emloop_init_fs` has to be called before the first pack is installed).

## Loading screen textures

`core/wasm_config/textures/progress_bar{,_bg}.png` are delivered with the config pack (`luanti/textures/bx`, set as `texture_path`) and override the progress bar of the client: the BX logo (`public/static/pics/bx_big.png`) in the top third, the stock bar below.
The loading screen has no background texture, the progress bar is the only customizable part. Its size is clamped to 200-600 x 24-72 px, and `progress_bar.png` is drawn with the size of `progress_bar_bg.png`, so both have to have the same size (256x72).

Regenerate them (e.g. after a runtime update) from the stock textures of the base pack:

```sh
T=$(mktemp -d)
zstd -dc wasm/runtime/packs/base.pack | tar x -C $T ./luanti/textures/base/pack/progress_bar.png ./luanti/textures/base/pack/progress_bar_bg.png
python3 core/wasm_config/textures/generate.py public/static/pics/bx_big.png \
	$T/luanti/textures/base/pack/progress_bar_bg.png $T/luanti/textures/base/pack/progress_bar.png core/wasm_config/textures
```
