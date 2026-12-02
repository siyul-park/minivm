# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.334 µs · 0B · 0a | 8.295 µs · 0B · 0a | 5.375 µs · 0B · 0a | 1.55× | — | 2.209 µs · 1024B · 128a | 38.22 µs · 96288B · 388a | 17.52 µs · 14376B · 256a | 73.57 µs · 78017B · 770a | 13.88 µs · 5712B · 266a | — | 31.62 µs · 2308B · 276a |
| any-add-fused | 6.22 ms · 0B · 0a | 6.18 ms · 0B · 0a | 435.6 µs · 0B · 0a | 14.3× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.55 ms · 1600933B · 200021a |
| any-add-split | 8.921 ms · 0B · 0a | 6.184 ms · 0B · 0a | 440.6 µs · 0B · 0a | 20.2× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.54 ms · 1600955B · 200021a |
| binary-trees | 1.694 ms · 768B · 8a | 1.697 ms · 768B · 8a | 616.5 µs · 768B · 8a | 2.75× | — | 290 µs · 201936B · 8414a | 3.761 ms · 1468184B · 62877a | 10.7 ms · 6995682B · 92703a | 9.099 ms · 5198693B · 69052a | 28.07 ms · 19457601B · 280714a | — | 27.96 ms · 15128170B · 446106a |
| branch-tree | 1.012 µs · 0B · 0a | 21 ns · 0B · 0a | 84.01 ns · 0B · 0a | 12× | 629.1 ns · 16B · 1a | 160.7 ns · 0B · 0a | 47.71 µs · 95384B · 660a | 15.31 µs · 2464B · 9a | 26.39 µs · 1992B · 196a | 24.04 µs · 2168B · 203a | — | 20.7 µs · 1640B · 219a |
| checked-sum | 5.08 ms · 0B · 0a | 4.699 ms · 0B · 0a | 239.2 µs · 0B · 0a | 21.2× | — | 88.05 µs · 0B · 0a | 15.11 ms · 4090057B · 499991a | — | 31.11 ms · 4780622B · 597520a | 17.67 ms · 3982819B · 497781a | — | 16.1 ms · 1600969B · 200022a |
| closure-counter | 5.177 µs · 64B · 2a | 5.123 µs · 64B · 2a | 937.9 ns · 64B · 2a | 5.52× | — | 40.52 ns · 0B · 0a | 43.14 µs · 92272B · 261a | 12.96 µs · 151B · 3a | 18.86 µs · 1264B · 13a | 81.13 µs · 58312B · 659a | — | 88.64 µs · 35628B · 922a |
| coroutine-gen | 58.15 µs · 128B · 2a | 58.84 µs · 128B · 2a | 58.24 µs · 128B · 2a | 0.999× | — | 42.22 µs · 208B · 7a | — | 342.2 µs · 149936B · 649a | 619.7 µs · 330650B · 6719a | 202.5 µs · 91800B · 3646a | — | — |
| fannkuch | 660.8 µs · 34608B · 1442a | 622.8 µs · 34608B · 1442a | 216.5 µs · 34608B · 1442a | 3.05× | — | 36.25 µs · 17280B · 720a | 1.998 ms · 456580B · 25621a | 1.569 ms · 443135B · 1460a | 19.46 ms · 14005336B · 164946a | 3.314 ms · 1367677B · 16944a | — | 4.673 ms · 2501430B · 88439a |
| fnv1a64 | 113.7 µs · 16400B · 2049a | 113.4 µs · 16400B · 2049a | 1.159 µs · 16400B · 2049a | 98.1× | — | 903.9 ns · 0B · 0a | 164.2 µs · 120808B · 3838a | — | 1.391 ms · 608259B · 18475a | 377.4 µs · 162921B · 7429a | — | 154.6 µs · 17282B · 2074a |
| host-call | 454.7 µs · 41752B · 3080a | 470.1 µs · 41752B · 3080a | 468.5 µs · 41752B · 3080a | 0.971× | — | 3.317 µs · 0B · 0a | 183.3 µs · 139264B · 3073a | 128.1 µs · 22536B · 1079a | 761.7 µs · 158048B · 14585a | 105.1 µs · 14920B · 1799a | — | 553.1 µs · 340640B · 9231a |
| i64-wide-fib | 26.25 ms · 2913456B · 364178a | 19.85 ms · 1942288B · 242785a | 682.3 µs · 16B · 1a | 38.5× | — | 239.5 µs · 0B · 0a | 24.96 µs · 90520B · 52a | — | 157 ms · 64193328B · 1942306a | 360.5 ms · 253472672B · 4248840a | — | 124.4 ms · 98686586B · 2138708a |
| indirect-recursive-fib | 973.2 µs · 0B · 0a | 975.1 µs · 0B · 0a | 60.6 µs · 0B · 0a | 16.1× | 99.39 µs · 8B · 1a | 35 µs · 0B · 0a | 2.059 ms · 319346B · 28655a | 1.959 ms · 703B · 2a | 2.469 ms · 4680B · 39a | 11.87 ms · 10158204B · 109494a | — | 24.01 ms · 13061284B · 394061a |
| iterative-fib | 891.8 ns · 0B · 0a | 883.2 ns · 0B · 0a | 80.48 ns · 0B · 0a | 11.1× | 86.13 ns · 8B · 1a | 12.43 ns · 0B · 0a | 25.08 µs · 90592B · 61a | 1.167 µs · 159B · 0a | 4.25 µs · 368B · 20a | 6.087 µs · 2448B · 88a | — | 6.215 µs · 944B · 81a |
| mandelbrot | 231.7 µs · 0B · 0a | 193.2 µs · 0B · 0a | 11.29 µs · 0B · 0a | 20.5× | — | 6.332 µs · 0B · 0a | 917.7 µs · 292345B · 25008a | 506.6 µs · 169408B · 661a | 8.157 ms · 5558654B · 104191a | 1.458 ms · 324979B · 23643a | — | 1.527 ms · 365400B · 22513a |
| map-churn | 2.528 ms · 786608B · 49a | 2.464 ms · 786608B · 49a | 660.1 µs · 786608B · 49a | 3.83× | — | 688.1 µs · 19024B · 5a | — | 11.94 ms · 7213790B · 6563a | 15.65 ms · 2369298B · 176707a | — | — | 50.82 ms · 24395122B · 725811a |
| map-iter | 3.032 ms · 249040B · 24645a | 3.056 ms · 249040B · 24645a | 3.009 ms · 249040B · 24645a | 1.01× | — | 543.7 µs · 19024B · 5a | — | 12.14 ms · 6177856B · 26325a | 23.6 ms · 13957136B · 201529a | — | — | 5.945 ms · 972928B · 93724a |
| map-ops | 61.56 µs · 12976B · 4a | 61.6 µs · 12976B · 4a | 11.76 µs · 12976B · 4a | 5.23× | — | 11.27 µs · 4904B · 3a | — | 287 µs · 114328B · 198a | 377.8 µs · 66728B · 4078a | — | — | 1.097 ms · 501522B · 15813a |
| map-string | 6.6 ms · 174184B · 9244a | 6.625 ms · 174184B · 9244a | 2.113 ms · 714024B · 14110a | 3.12× | — | 1.121 ms · 52632B · 2112a | 8.165 ms · 1463605B · 126292a | 9.473 ms · 967174B · 9917a | 16.35 ms · 590603B · 59508a | 8.757 ms · 1037300B · 80209a | — | 9.551 ms · 1281265B · 94104a |
| mat-mul | 313.1 µs · 6216B · 6a | 312.7 µs · 6216B · 6a | 8.707 µs · 6216B · 6a | 36× | — | 5.579 µs · 6144B · 3a | 1.36 ms · 431716B · 34871a | 676.8 µs · 143168B · 478a | 1.205 ms · 61304B · 537a | 1.459 ms · 90712B · 9350a | — | 924.1 µs · 36612B · 6036a |
| n-body | 497.3 µs · 504B · 14a | 412.7 µs · 504B · 14a | 19.13 µs · 504B · 14a | 26× | — | 7.368 µs · 0B · 0a | 1.482 ms · 386898B · 35892a | 1.227 ms · 258913B · 2002a | 3.214 ms · 658435B · 81545a | 2.386 ms · 382715B · 34975a | — | 1.747 ms · 445462B · 20669a |
| n-queens | 276.5 µs · 120B · 6a | 317.4 µs · 120B · 6a | 31.88 µs · 120B · 6a | 8.68× | — | 6.019 µs · 0B · 0a | 923.7 µs · 234865B · 17784a | 569.5 µs · 14423B · 63a | 1.096 ms · 7424B · 35a | 1.401 ms · 410346B · 5147a | — | 2.012 ms · 766003B · 33371a |
| naive-checksum | 189.4 µs · 0B · 0a | 107.8 µs · 0B · 0a | 8.8 µs · 0B · 0a | 21.5× | — | 2.763 µs · 0B · 0a | 605.1 µs · 235753B · 18206a | 483.3 µs · 174768B · 682a | 855.9 µs · 155641B · 19402a | 754.5 µs · 163816B · 20409a | — | 312.3 µs · 8977B · 2071a |
| permutation-flips | 104 µs · 7680B · 128a | 103.8 µs · 7680B · 128a | 16.55 µs · 7680B · 128a | 6.28× | — | 1.879 ns · 0B · 0a | 565.5 µs · 292857B · 9856a | 235.2 µs · 78808B · 451a | 525.6 µs · 122504B · 765a | 488.5 µs · 111976B · 2368a | — | 985.9 ns · 528B · 13a |
| recursive-fib-20 | 581.2 µs · 0B · 0a | 583.5 µs · 0B · 0a | 47.28 µs · 0B · 0a | 12.3× | 42.79 µs · 8B · 1a | 21.53 µs · 0B · 0a | 1.927 ms · 319346B · 28655a | 2.181 ms · 704B · 2a | 2.975 ms · 4680B · 39a | 11.57 ms · 9807922B · 109494a | — | 10.57 ms · 8302658B · 192847a |
| recursive-fib-35 | 794.6 ms · 0B · 0a | 796 ms · 0B · 0a | 64 ms · 0B · 0a | 12.4× | 58.29 ms · 8B · 1a | 29.22 ms · 0B · 0a | 2.574 s · 312797856B · 39088172a | 3.015 s · 971008B · 3793a | 4.045 s · 375360B · 46373a | 15.85 s · 13378021552B · 149349986a | — | — |
| sieve | 15.54 µs · 1048B · 2a | 15.36 µs · 1048B · 2a | 976.6 ns · 1048B · 2a | 15.9× | 1.028 µs · 8B · 1a | 372.5 ns · 0B · 0a | 144.4 µs · 122504B · 1611a | 51.52 µs · 18416B · 44a | 84.14 µs · 1872B · 25a | 77.83 µs · 5704B · 30a | — | 81.09 µs · 4368B · 795a |
| sort-stress | 389.3 µs · 5136B · 512a | 370.3 µs · 5136B · 512a | 12.83 µs · 5136B · 512a | 30.3× | — | 5.395 µs · 1024B · 2a | 1.257 ms · 270945B · 19965a | 844.3 µs · 36567B · 365a | 1.796 ms · 49104B · 3621a | 1.794 ms · 23448B · 2034a | — | 926.8 µs · 17473B · 1708a |
| spectral-norm | 427.3 µs · 648B · 6a | 347 µs · 648B · 6a | 8.684 µs · 648B · 6a | 49.2× | — | 7.063 µs · 576B · 3a | 1.985 ms · 571370B · 54822a | 1.082 ms · 234784B · 925a | 2.437 ms · 275337B · 33729a | 4.639 ms · 2457136B · 52718a | — | 4.085 ms · 2448029B · 74233a |
| string-build | 602 µs · 85408B · 4107a | 589.9 µs · 85408B · 4107a | 544.6 µs · 85408B · 4107a | 1.11× | — | 381.5 µs · 855890B · 5001a | 2.484 ms · 2211274B · 36101a | 2.356 ms · 1078109B · 13859a | 3.169 ms · 1147381B · 26883a | 2.518 ms · 1326243B · 24469a | — | 3.084 ms · 2372770B · 41432a |
| string-compare | 1.001 ms · 21136B · 1284a | 998.5 µs · 21136B · 1284a | 217.8 µs · 21136B · 1284a | 4.6× | — | 63.54 µs · 9632B · 1585a | 1.663 ms · 296281B · 20528a | 1.132 ms · 59712B · 3431a | 2.343 ms · 50744B · 3848a | 1.828 ms · 209521B · 5520a | — | 2.376 ms · 503610B · 31846a |
| struct-tree-walk | 258.7 µs · 768B · 8a | 258.8 µs · 768B · 8a | 110.9 µs · 768B · 8a | 2.33× | — | 1.884 ns · 0B · 0a | 656.7 µs · 458379B · 5114a | 1.353 ms · 818512B · 11253a | 1.081 ms · 558960B · 6149a | 3.495 ms · 2570662B · 34797a | — | 1.166 µs · 600B · 17a |
| tail-ping-pong | 21.78 µs · 0B · 0a | 21.82 µs · 0B · 0a | 485.1 ns · 0B · 0a | 44.9× | — | 891.9 ns · 0B · 0a | 109 µs · 106112B · 2001a | 36.23 µs · 21856B · 85a | 110.4 µs · 13984B · 1726a | 117.2 µs · 14280B · 1731a | — | 537.2 µs · 348833B · 9016a |
| tail-sum | 21.73 µs · 0B · 0a | 21.73 µs · 0B · 0a | 673.1 ns · 0B · 0a | 32.3× | — | 303.1 ns · 0B · 0a | 109.6 µs · 106112B · 2001a | 36.37 µs · 21856B · 85a | 110.4 µs · 13984B · 1726a | 117 µs · 14280B · 1731a | — | 84.59 µs · 4608B · 1017a |
| typed-array-sum | 5.703 µs · 0B · 0a | 5.716 µs · 0B · 0a | 258.2 ns · 0B · 0a | 22.1× | 267.4 ns · 8B · 1a | 1.878 ns · 0B · 0a | 45.97 µs · 94208B · 513a | 8.392 µs · 4000B · 15a | 27.03 µs · 2080B · 238a | 17.19 µs · 2496B · 246a | — | — |
| xorshift-i64 | 103.4 µs · 18424B · 2046a | 104 µs · 18424B · 2046a | 1.363 µs · 18424B · 2046a | 75.9× | — | 356.5 ns · 0B · 0a | 104.7 µs · 107608B · 2188a | — | 980.4 µs · 447254B · 12735a | 429.3 µs · 199938B · 7772a | — | 102 µs · 13545B · 1317a |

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
