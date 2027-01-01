# Notice

Magellanica Photos is licensed under the [GNU Affero General Public License v3.0 only](LICENSE).

Releases up to and including 0.5.0 were published under the MIT license, and contributions made under it keep its notice:

```
MIT License

Copyright (c) 2026 Denis Mikhailychev

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## GeoNames

Place names come from [GeoNames](https://www.geonames.org), licensed [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The data is not part of this repository: the `load-places` command downloads it.

## json.lua

The Lightroom plugin reads the server's answers with [json.lua](https://github.com/rxi/json.lua) 0.1.2, copyright (c) 2020 rxi, under the MIT license. Its text is at the top of `lightroom/Magellanica.lrplugin/json.lua`.

## Other software in the images

The container images carry the license texts of the Go modules, JavaScript packages and fonts they are built from, and of FFmpeg and LibRaw with the address of their source, in `/usr/share/doc/magellanica-photos/third-party/`. Debian packages keep theirs in `/usr/share/doc/`, and the Python packages of the ML service's image beside their code. `tokenizers` and `kernels` carry none there: their Apache License 2.0 is in `third-party/`. The models that service downloads at its first start are not part of the image.
