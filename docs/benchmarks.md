# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.326 µs · 0B · 0a | 6.293 µs · 0B · 0a | 3.898 µs · 0B · 0a | 1.62× | — | 1.87 µs · 1024B · 128a | 25.89 µs · 96288B · 388a | 13.59 µs · 14376B · 256a | 54.74 µs · 78016B · 770a | 10.49 µs · 5712B · 266a | — | 23.34 µs · 2308B · 276a |
| any-add-fused | 4.64 ms · 0B · 0a | 4.638 ms · 0B · 0a | 116.8 µs · 0B · 0a | 39.7× | — | 31.38 µs · 0B · 0a | — | — | — | — | — | 9.91 ms · 1600928B · 200021a |
| any-add-split | 6.416 ms · 0B · 0a | 4.628 ms · 0B · 0a | 115.7 µs · 0B · 0a | 55.4× | — | 31.47 µs · 0B · 0a | — | — | — | — | — | 9.938 ms · 1600889B · 200020a |
| async-gather | 157.6 µs · 97400B · 429a | 154.7 µs · 97400B · 429a | 160.8 µs · 170368B · 1387a | 0.98× | — | 181.7 µs · 3373B · 66a | — | 1.274 ms · 7219452B · 3249a | 1.036 ms · 777241B · 9707a | 317.8 µs · 186105B · 4529a | — | 305.1 µs · 60319B · 2660a |
| binary-trees | 1.201 ms · 768B · 8a | 1.197 ms · 768B · 8a | 439 µs · 768B · 8a | 2.74× | — | 226 µs · 201936B · 8414a | 2.947 ms · 1468186B · 62877a | 7.987 ms · 6995677B · 92703a | 7.023 ms · 5198712B · 69052a | 20.02 ms · 19457599B · 280714a | — | 22.2 ms · 15128169B · 446106a |
| branch-tree | 835.2 ns · 0B · 0a | 14.09 ns · 0B · 0a | 76.97 ns · 0B · 0a | 10.9× | 642.3 ns · 16B · 1a | 109.8 ns · 0B · 0a | 33.02 µs · 95384B · 660a | 11.12 µs · 2464B · 9a | 20.07 µs · 1992B · 196a | 17.11 µs · 2168B · 203a | — | 14.43 µs · 1640B · 219a |
| channel-pingpong | 339.2 µs · 60600B · 2081a | 346.7 µs · 60600B · 2081a | 415.6 µs · 60600B · 2081a | 0.816× | — | 176.4 µs · 262B · 3a | — | — | — | — | — | 301.7 µs · 34960B · 3117a |
| checked-sum | 4.344 ms · 0B · 0a | 3.72 ms · 0B · 0a | 255.4 µs · 0B · 0a | 17× | — | 70.3 µs · 0B · 0a | 12.39 ms · 4090056B · 499991a | — | 22.57 ms · 4780617B · 597520a | 12.79 ms · 3982818B · 497781a | — | 10.98 ms · 1600939B · 200021a |
| closure-counter | 4.339 µs · 64B · 2a | 4.337 µs · 64B · 2a | 673.7 ns · 64B · 2a | 6.44× | — | 42.94 ns · 0B · 0a | 30.74 µs · 92272B · 261a | 11.1 µs · 152B · 3a | 14.91 µs · 1264B · 13a | 56.98 µs · 58312B · 659a | — | 69.41 µs · 35628B · 922a |
| coroutine-gen | 41.44 µs · 240B · 3a | 41.4 µs · 240B · 3a | 6.564 µs · 240B · 3a | 6.31× | — | 42.6 µs · 208B · 7a | — | 240.9 µs · 149936B · 649a | 434.4 µs · 330649B · 6719a | 143.7 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 107.7 µs · 672B · 6a | 107.8 µs · 688B · 6a | 36.22 µs · 672B · 6a | 2.97× | — | 90.4 µs · 400B · 13a | — | 535.7 µs · 299928B · 1300a | 2.202 ms · 1822977B · 27767a | 864.5 µs · 772901B · 14463a | — | — |
| fannkuch | 525.2 µs · 34608B · 1442a | 497.2 µs · 34608B · 1442a | 123.5 µs · 34608B · 1442a | 4.25× | — | 25.42 µs · 17280B · 720a | 1.537 ms · 456579B · 25621a | 1.188 ms · 443135B · 1460a | 14.66 ms · 14005363B · 164946a | 2.461 ms · 1367677B · 16944a | — | 3.469 ms · 2501437B · 88439a |
| fnv1a64 | 85.13 µs · 16400B · 2049a | 84.45 µs · 16400B · 2049a | 1.14 µs · 16400B · 2049a | 74.7× | — | 953.7 ns · 0B · 0a | 125.3 µs · 120808B · 3838a | — | 1.093 ms · 608274B · 18475a | 273.3 µs · 162921B · 7429a | — | 105 µs · 17282B · 2074a |
| host-call | 61.47 µs · 0B · 0a | 61.41 µs · 0B · 0a | 61.49 µs · 0B · 0a | 1× | — | 3.516 µs · 0B · 0a | 129.6 µs · 139264B · 3073a | 95.22 µs · 22536B · 1079a | 551.7 µs · 158048B · 14585a | 78.48 µs · 14920B · 1799a | — | 422 µs · 340634B · 9231a |
| i64-wide-fib | 18.12 ms · 2913456B · 364178a | 13.71 ms · 1942304B · 242785a | 451 µs · 16B · 1a | 40.2× | — | 247 µs · 0B · 0a | 17.44 µs · 90520B · 52a | — | 112.6 ms · 64193386B · 1942305a | 252.8 ms · 253472808B · 4248839a | — | 95.01 ms · 98686616B · 2138708a |
| indirect-recursive-fib | 731.8 µs · 0B · 0a | 730.6 µs · 0B · 0a | 43.88 µs · 0B · 0a | 16.7× | 80.3 µs · 8B · 1a | 29.11 µs · 0B · 0a | 1.466 ms · 319346B · 28655a | 1.593 ms · 704B · 2a | 1.877 ms · 4680B · 39a | 8.423 ms · 10158189B · 109494a | — | 18.22 ms · 13061288B · 394061a |
| iterative-fib | 716.5 ns · 0B · 0a | 711.8 ns · 0B · 0a | 65.09 ns · 0B · 0a | 11× | 77.37 ns · 8B · 1a | 12.22 ns · 0B · 0a | 18.05 µs · 90592B · 61a | 885.4 ns · 159B · 0a | 3.454 µs · 368B · 20a | 4.49 µs · 2448B · 88a | — | 4.283 µs · 944B · 81a |
| mandelbrot | 191 µs · 0B · 0a | 157.5 µs · 0B · 0a | 10.51 µs · 0B · 0a | 18.2× | — | 6.334 µs · 0B · 0a | 732.5 µs · 292346B · 25008a | 361.3 µs · 169408B · 661a | 5.918 ms · 5558654B · 104191a | 1.092 ms · 324978B · 23643a | — | 976.6 µs · 365394B · 22513a |
| map-churn | 1.943 ms · 786608B · 49a | 1.941 ms · 786608B · 49a | 546.1 µs · 786608B · 49a | 3.56× | — | 534.3 µs · 19024B · 5a | — | 8.962 ms · 7213779B · 6563a | 11.42 ms · 2369293B · 176707a | — | — | 39.43 ms · 24395148B · 725811a |
| map-items | 1.838 ms · 163232B · 4228a | 1.868 ms · 163232B · 4228a | 589.6 µs · 169984B · 4580a | 3.12× | — | 276.3 µs · 57584B · 929a | 5.017 ms · 4080457B · 69972a | — | 71.06 ms · 82246923B · 954372a | 6.024 ms · 3412806B · 134876a | — | 4.994 ms · 1747171B · 139270a |
| map-iter | 1.359 ms · 58320B · 101a | 1.357 ms · 58320B · 101a | 209.1 µs · 58320B · 101a | 6.5× | — | 391.6 µs · 19024B · 5a | — | 9.251 ms · 6177869B · 26325a | 15.89 ms · 13957135B · 201529a | — | — | 4.404 ms · 972929B · 93724a |
| map-ops | 50.7 µs · 12976B · 4a | 50.61 µs · 12976B · 4a | 10.09 µs · 12976B · 4a | 5.02× | — | 8.506 µs · 4904B · 3a | — | 205.7 µs · 114327B · 198a | 278.3 µs · 66728B · 4078a | — | — | 828 µs · 501517B · 15813a |
| map-string | 4.961 ms · 174184B · 9244a | 5.14 ms · 174184B · 9244a | 1.425 ms · 625264B · 13360a | 3.48× | — | 840.9 µs · 52632B · 2112a | 6.437 ms · 1463604B · 126292a | 7.518 ms · 967100B · 9917a | 12.33 ms · 590597B · 59508a | 6.264 ms · 1037257B · 80209a | — | 6.689 ms · 1281191B · 94103a |
| mat-mul | 246.5 µs · 6216B · 6a | 246 µs · 6216B · 6a | 7.233 µs · 6216B · 6a | 34.1× | — | 4.903 µs · 6144B · 3a | 1.027 ms · 431715B · 34871a | 496.7 µs · 143169B · 478a | 870.2 µs · 61304B · 537a | 1.053 ms · 90712B · 9350a | — | 615.3 µs · 36613B · 6036a |
| n-body | 400.1 µs · 504B · 14a | 336.2 µs · 504B · 14a | 14.15 µs · 504B · 14a | 28.3× | — | 5.804 µs · 0B · 0a | 1.102 ms · 386898B · 35892a | 846.1 µs · 258913B · 2002a | 2.331 ms · 658438B · 81545a | 1.755 ms · 382714B · 34975a | — | 1.193 ms · 445462B · 20669a |
| n-queens | 226.4 µs · 120B · 6a | 258.4 µs · 120B · 6a | 22.62 µs · 120B · 6a | 10× | — | 4.303 µs · 0B · 0a | 740.6 µs · 234865B · 17784a | 435.7 µs · 14423B · 63a | 866.6 µs · 7424B · 35a | 1.07 ms · 410346B · 5147a | — | 1.407 ms · 766001B · 33371a |
| naive-checksum | 163.1 µs · 0B · 0a | 95.37 µs · 0B · 0a | 10.12 µs · 0B · 0a | 16.1× | — | 2.575 µs · 0B · 0a | 468.8 µs · 235753B · 18206a | 394.6 µs · 174768B · 682a | 679.1 µs · 155641B · 19402a | 587.2 µs · 163817B · 20409a | — | 228.8 µs · 8977B · 2071a |
| parallel-fanout | 1.997 ms · 30280B · 461a | 2.012 ms · 30280B · 461a | 363 µs · 30280B · 461a | 5.5× | — | 278.1 µs · 432B · 10a | 32.01 ms · 10262768B · 1271576a | 24.41 ms · 12562176B · 49071a | 41.02 ms · 10460912B · 1307575a | 34.8 ms · 10461943B · 1307592a | — | 7.191 ms · 1056057B · 262412a |
| permutation-flips | 86.56 µs · 7680B · 128a | 87.58 µs · 7680B · 128a | 13.22 µs · 7680B · 128a | 6.55× | — | 2.063 ns · 0B · 0a | 419.9 µs · 292857B · 9856a | 175.9 µs · 78808B · 451a | 398 µs · 122504B · 765a | 371.5 µs · 111976B · 2368a | — | 765.1 ns · 528B · 13a |
| recursive-fib-20 | 459.5 µs · 0B · 0a | 440 µs · 0B · 0a | 30.5 µs · 0B · 0a | 15.1× | 43.1 µs · 8B · 1a | 22.45 µs · 0B · 0a | 1.42 ms · 319345B · 28655a | 1.611 ms · 703B · 2a | 1.96 ms · 4680B · 39a | 8.295 ms · 9807914B · 109494a | — | 8.265 ms · 8302668B · 192847a |
| recursive-fib-35 | 579.8 ms · 0B · 0a | 594.2 ms · 0B · 0a | 42.18 ms · 0B · 0a | 13.7× | 58.79 ms · 8B · 1a | 30.87 ms · 0B · 0a | 1.901 s · 312797360B · 39088167a | 2.225 s · 971008B · 3793a | 2.763 s · 375360B · 46373a | 11.31 s · 13378021648B · 149349964a | — | — |
| sieve | 12.18 µs · 1048B · 2a | 12.15 µs · 1048B · 2a | 685.1 ns · 1048B · 2a | 17.8× | 710.5 ns · 8B · 1a | 287.9 ns · 0B · 0a | 100.6 µs · 122504B · 1611a | 39.01 µs · 18416B · 44a | 63.7 µs · 1872B · 25a | 56.54 µs · 5704B · 30a | — | 56.5 µs · 4368B · 795a |
| sort-stress | 324.9 µs · 5136B · 512a | 302.4 µs · 5136B · 512a | 9.318 µs · 5136B · 512a | 34.9× | — | 4.181 µs · 1024B · 2a | 988.4 µs · 270945B · 19965a | 659.4 µs · 36568B · 365a | 1.308 ms · 49104B · 3621a | 1.3 ms · 23448B · 2034a | — | 667.9 µs · 17473B · 1708a |
| spectral-norm | 340.6 µs · 648B · 6a | 287.8 µs · 648B · 6a | 8.757 µs · 648B · 6a | 38.9× | — | 3.916 µs · 576B · 3a | 1.498 ms · 571371B · 54822a | 830 µs · 234784B · 925a | 1.859 ms · 275337B · 33729a | 3.361 ms · 2457136B · 52718a | — | 2.909 ms · 2447994B · 74233a |
| string-build | 469.5 µs · 85408B · 4107a | 456.5 µs · 85408B · 4107a | 378.8 µs · 85408B · 4107a | 1.24× | — | 280.3 µs · 855889B · 5001a | 1.657 ms · 2211272B · 36101a | 1.65 ms · 1078109B · 13859a | 2.286 ms · 1147382B · 26883a | 1.752 ms · 1326243B · 24469a | — | 2.133 ms · 2372762B · 41432a |
| string-compare | 782.5 µs · 21136B · 1284a | 784.6 µs · 21136B · 1284a | 144.1 µs · 21136B · 1284a | 5.43× | — | 53.84 µs · 9632B · 1585a | 1.268 ms · 296281B · 20528a | 860.1 µs · 59712B · 3431a | 1.715 ms · 50744B · 3848a | 1.334 ms · 209521B · 5520a | — | 1.606 ms · 503603B · 31846a |
| struct-tree-walk | 177.2 µs · 768B · 8a | 178.6 µs · 768B · 8a | 80.95 µs · 768B · 8a | 2.19× | — | 2.049 ns · 0B · 0a | 516.3 µs · 458378B · 5114a | 1.06 ms · 818512B · 11253a | 851.2 µs · 558961B · 6149a | 2.496 ms · 2570663B · 34797a | — | 867.3 ns · 600B · 17a |
| tail-ping-pong | 16.91 µs · 0B · 0a | 17.27 µs · 0B · 0a | 406.3 ns · 0B · 0a | 41.6× | — | 790.3 ns · 0B · 0a | 82.53 µs · 106112B · 2001a | 26 µs · 21856B · 85a | 87.01 µs · 13984B · 1726a | 89.94 µs · 14280B · 1731a | — | 386.3 µs · 348832B · 9016a |
| tail-sum | 16.84 µs · 0B · 0a | 17 µs · 0B · 0a | 574.6 ns · 0B · 0a | 29.3× | — | 323.8 ns · 0B · 0a | 81.08 µs · 106112B · 2001a | 25.84 µs · 21855B · 85a | 86.89 µs · 13984B · 1726a | 90.37 µs · 14280B · 1731a | — | 58.54 µs · 4608B · 1017a |
| typed-array-sum | 4.522 µs · 0B · 0a | 4.504 µs · 0B · 0a | 234.9 ns · 0B · 0a | 19.3× | 190.1 ns · 8B · 1a | 2.062 ns · 0B · 0a | 32.53 µs · 94208B · 513a | 6.053 µs · 4000B · 15a | 20.81 µs · 2080B · 238a | 13.14 µs · 2496B · 246a | — | — |
| xorshift-i64 | 76.52 µs · 18424B · 2046a | 73.6 µs · 18424B · 2046a | 1.122 µs · 18424B · 2046a | 68.2× | — | 355 ns · 0B · 0a | 75.7 µs · 107608B · 2188a | — | 708.5 µs · 447264B · 12736a | 289.1 µs · 199937B · 7772a | — | 67.65 µs · 13545B · 1317a |

<!-- benchmark-table:end -->

## Method

The timed loop excludes fixture loading, compilation, module construction, function lookup, and correctness checks where the runtime permits it. `quick`, `standard`, and `deep` use 100 ms, 300 ms, and 1 s target times; `—` denotes an unavailable or intentionally inapplicable runtime.

CI publishes this table from a shared `ubuntu-24.04-arm` runner: `standard` on each code push to `main`, `deep` weekly. Read it as ratios between runtimes in one run. Differences between two runs include runner noise, and numbers from another machine are not comparable. Use `make benchmark-diff` to judge a change.

## Ownership

- `benchmarks/registry` owns benchmark metadata and runtime source attachment.
- `benchmarks/fixtures` owns benchmark source and native implementations.
- `benchmarks/cmd/benchreport` owns this generated table.

## Related

- `../benchmarks/README.md` — fixture, registry, runtime, and measurement contract
- `writing.md` — Markdown document rules
- `testing.md` — test structure and validation
