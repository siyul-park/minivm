# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.217 µs · 0B · 0a | 8.215 µs · 0B · 0a | 5.398 µs · 0B · 0a | 1.52× | — | 2.215 µs · 1024B · 128a | 37.03 µs · 96289B · 388a | 19.44 µs · 14376B · 256a | 79.74 µs · 78016B · 770a | 14.85 µs · 5712B · 266a | — | 30.91 µs · 2308B · 276a |
| any-add-fused | 6.178 ms · 0B · 0a | 6.146 ms · 0B · 0a | 434.9 µs · 0B · 0a | 14.2× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.51 ms · 1600905B · 200020a |
| any-add-split | 8.825 ms · 0B · 0a | 6.149 ms · 0B · 0a | 148.2 µs · 0B · 0a | 59.6× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.94 ms · 1600981B · 200021a |
| binary-trees | 1.729 ms · 768B · 8a | 1.732 ms · 768B · 8a | 614.3 µs · 768B · 8a | 2.81× | — | 293.1 µs · 201936B · 8414a | 3.876 ms · 1468184B · 62877a | 10.47 ms · 6995676B · 92703a | 8.886 ms · 5198696B · 69052a | 28.02 ms · 19457601B · 280714a | — | 28.81 ms · 15128168B · 446106a |
| branch-tree | 940.7 ns · 0B · 0a | 16.53 ns · 0B · 0a | 93.36 ns · 0B · 0a | 10.1× | 625.9 ns · 16B · 1a | 160.4 ns · 0B · 0a | 44.92 µs · 95384B · 660a | 15.24 µs · 2464B · 9a | 26.73 µs · 1992B · 196a | 24.51 µs · 2168B · 203a | — | 20.62 µs · 1640B · 219a |
| checked-sum | 5.082 ms · 0B · 0a | 4.723 ms · 0B · 0a | 238.9 µs · 0B · 0a | 21.3× | — | 88 µs · 0B · 0a | 15.62 ms · 4090069B · 499991a | — | 31.8 ms · 4780630B · 597520a | 18.47 ms · 3982820B · 497781a | — | 16.13 ms · 1600980B · 200022a |
| closure-counter | 5.189 µs · 64B · 2a | 5.188 µs · 64B · 2a | 918.2 ns · 64B · 2a | 5.65× | — | 40.11 ns · 0B · 0a | 41.48 µs · 92272B · 261a | 12.83 µs · 151B · 3a | 19.38 µs · 1264B · 13a | 79.97 µs · 58312B · 659a | — | 90.47 µs · 35629B · 922a |
| coroutine-gen | 57.63 µs · 128B · 2a | 57.85 µs · 128B · 2a | 57.8 µs · 128B · 2a | 0.997× | — | 42.36 µs · 208B · 7a | — | 359.1 µs · 149936B · 649a | 625.6 µs · 330649B · 6719a | 214.1 µs · 91800B · 3646a | — | — |
| fannkuch | 659.6 µs · 34608B · 1442a | 626.7 µs · 34608B · 1442a | 213.6 µs · 34608B · 1442a | 3.09× | — | 35.7 µs · 17280B · 720a | 2.031 ms · 456578B · 25621a | 1.566 ms · 443136B · 1460a | 19.34 ms · 14005362B · 164946a | 3.386 ms · 1367679B · 16944a | — | 4.728 ms · 2501442B · 88439a |
| fnv1a64 | 113.8 µs · 16400B · 2049a | 114.1 µs · 16400B · 2049a | 1.159 µs · 16400B · 2049a | 98.2× | — | 902.6 ns · 0B · 0a | 163 µs · 120808B · 3838a | — | 1.474 ms · 608249B · 18475a | 392.8 µs · 162921B · 7429a | — | 153.7 µs · 17282B · 2074a |
| host-call | 465.5 µs · 41752B · 3080a | 470.1 µs · 41752B · 3080a | 469 µs · 41752B · 3080a | 0.993× | — | 3.312 µs · 0B · 0a | 181.4 µs · 139264B · 3073a | 129.8 µs · 22536B · 1079a | 790 µs · 158049B · 14585a | 107.3 µs · 14920B · 1799a | — | 557.3 µs · 340640B · 9231a |
| i64-wide-fib | 27.07 ms · 2913456B · 364178a | 19.79 ms · 1942304B · 242785a | 679.5 µs · 16B · 1a | 39.8× | — | 239.2 µs · 0B · 0a | 23.48 µs · 90520B · 52a | — | 159 ms · 64193240B · 1942305a | 350.6 ms · 253472896B · 4248842a | — | 128.7 ms · 98686666B · 2138708a |
| indirect-recursive-fib | 971.7 µs · 0B · 0a | 978.6 µs · 0B · 0a | 60.48 µs · 0B · 0a | 16.1× | 100.3 µs · 8B · 1a | 35.05 µs · 0B · 0a | 2.077 ms · 319346B · 28655a | 1.95 ms · 703B · 2a | 2.58 ms · 4680B · 39a | 11.9 ms · 10158192B · 109494a | — | 24 ms · 13061291B · 394061a |
| iterative-fib | 887.9 ns · 0B · 0a | 878.7 ns · 0B · 0a | 82.73 ns · 0B · 0a | 10.7× | 85.09 ns · 8B · 1a | 11.9 ns · 0B · 0a | 23.69 µs · 90592B · 61a | 1.183 µs · 160B · 0a | 4.235 µs · 368B · 20a | 6.171 µs · 2448B · 88a | — | 6.161 µs · 944B · 81a |
| mandelbrot | 228.2 µs · 0B · 0a | 191.2 µs · 0B · 0a | 11.26 µs · 0B · 0a | 20.3× | — | 6.324 µs · 0B · 0a | 947.3 µs · 292345B · 25008a | 510 µs · 169408B · 661a | 8.204 ms · 5558652B · 104191a | 1.492 ms · 324978B · 23643a | — | 1.518 ms · 365405B · 22513a |
| map-churn | 2.471 ms · 786608B · 49a | 2.462 ms · 786608B · 49a | 650 µs · 786608B · 49a | 3.8× | — | 686.2 µs · 19024B · 5a | — | 11.5 ms · 7213815B · 6563a | 15.61 ms · 2369314B · 176707a | — | — | 52.04 ms · 24395176B · 725811a |
| map-iter | 3.028 ms · 249040B · 24645a | 3.031 ms · 249040B · 24645a | 3.015 ms · 249040B · 24645a | 1× | — | 535.5 µs · 19024B · 5a | — | 12.35 ms · 6177859B · 26325a | 22.76 ms · 13957133B · 201529a | — | — | 6.068 ms · 972938B · 93724a |
| map-ops | 60.69 µs · 12976B · 4a | 60.62 µs · 12976B · 4a | 11.54 µs · 12976B · 4a | 5.26× | — | 10.87 µs · 4904B · 3a | — | 280 µs · 114328B · 198a | 381.2 µs · 66728B · 4078a | — | — | 1.139 ms · 501526B · 15813a |
| map-string | 6.517 ms · 174184B · 9244a | 6.506 ms · 174184B · 9244a | 2.085 ms · 772464B · 14033a | 3.13× | — | 1.114 ms · 52632B · 2112a | 8.153 ms · 1463607B · 126292a | 9.473 ms · 967160B · 9917a | 16.13 ms · 590613B · 59508a | 8.719 ms · 1037345B · 80210a | — | 9.356 ms · 1281256B · 94104a |
| mat-mul | 310.7 µs · 6216B · 6a | 310.5 µs · 6216B · 6a | 8.533 µs · 6216B · 6a | 36.4× | — | 5.483 µs · 6144B · 3a | 1.369 ms · 431715B · 34871a | 683.4 µs · 143168B · 478a | 1.204 ms · 61304B · 537a | 1.457 ms · 90712B · 9350a | — | 925.7 µs · 36614B · 6036a |
| n-body | 495.5 µs · 504B · 14a | 413.1 µs · 504B · 14a | 18.73 µs · 504B · 14a | 26.5× | — | 7.349 µs · 0B · 0a | 1.521 ms · 386898B · 35892a | 1.226 ms · 258913B · 2002a | 3.319 ms · 658435B · 81545a | 2.438 ms · 382714B · 34975a | — | 1.747 ms · 445464B · 20669a |
| n-queens | 277.1 µs · 120B · 6a | 317.8 µs · 120B · 6a | 31.24 µs · 120B · 6a | 8.87× | — | 6.018 µs · 0B · 0a | 961.7 µs · 234865B · 17784a | 573.2 µs · 14423B · 63a | 1.095 ms · 7424B · 35a | 1.411 ms · 410346B · 5147a | — | 2.014 ms · 766005B · 33371a |
| naive-checksum | 189.5 µs · 0B · 0a | 107.9 µs · 0B · 0a | 8.736 µs · 0B · 0a | 21.7× | — | 2.759 µs · 0B · 0a | 623.6 µs · 235753B · 18206a | 481.4 µs · 174768B · 682a | 905.7 µs · 155641B · 19402a | 832.7 µs · 163817B · 20409a | — | 312.1 µs · 8977B · 2071a |
| permutation-flips | 103.7 µs · 7680B · 128a | 103.9 µs · 7680B · 128a | 17.08 µs · 7680B · 128a | 6.07× | — | 1.877 ns · 0B · 0a | 562.5 µs · 292858B · 9856a | 235.3 µs · 78808B · 451a | 524.4 µs · 122504B · 765a | 494.5 µs · 111976B · 2368a | — | 1.092 µs · 528B · 13a |
| recursive-fib-20 | 579.2 µs · 0B · 0a | 584.1 µs · 0B · 0a | 47.34 µs · 0B · 0a | 12.2× | 42.76 µs · 8B · 1a | 21.44 µs · 0B · 0a | 1.984 ms · 319345B · 28655a | 2.158 ms · 704B · 2a | 2.969 ms · 4680B · 39a | 11.41 ms · 9807925B · 109494a | — | 11.4 ms · 8302715B · 192848a |
| recursive-fib-35 | 791.3 ms · 0B · 0a | 794.3 ms · 0B · 0a | 64.12 ms · 0B · 0a | 12.3× | 58.2 ms · 8B · 1a | 29.16 ms · 0B · 0a | 2.664 s · 312797536B · 39088168a | 2.93 s · 971008B · 3793a | 4.04 s · 375360B · 46373a | 15.44 s · 13378016224B · 149349951a | — | — |
| sieve | 15.18 µs · 1048B · 2a | 15.21 µs · 1048B · 2a | 908.8 ns · 1048B · 2a | 16.7× | 1.03 µs · 8B · 1a | 350.9 ns · 0B · 0a | 137.7 µs · 122504B · 1611a | 50.38 µs · 18415B · 44a | 84.32 µs · 1872B · 25a | 77.21 µs · 5704B · 30a | — | 81.32 µs · 4368B · 795a |
| sort-stress | 388.1 µs · 5136B · 512a | 369.7 µs · 5136B · 512a | 12.8 µs · 5136B · 512a | 30.3× | — | 5.795 µs · 1024B · 2a | 1.321 ms · 270945B · 19965a | 856.5 µs · 36568B · 365a | 1.791 ms · 49104B · 3621a | 1.784 ms · 23448B · 2034a | — | 933 µs · 17473B · 1708a |
| spectral-norm | 427.1 µs · 648B · 6a | 350.5 µs · 648B · 6a | 8.324 µs · 648B · 6a | 51.3× | — | 7.055 µs · 576B · 3a | 2.093 ms · 571371B · 54822a | 1.083 ms · 234783B · 925a | 2.503 ms · 275337B · 33729a | 4.583 ms · 2457135B · 52718a | — | 4.34 ms · 2448020B · 74233a |
| string-build | 622.8 µs · 85408B · 4107a | 606.2 µs · 85408B · 4107a | 562.7 µs · 85408B · 4107a | 1.11× | — | 355.2 µs · 855890B · 5001a | 2.379 ms · 2211273B · 36101a | 2.304 ms · 1078110B · 13859a | 3.16 ms · 1147381B · 26883a | 2.49 ms · 1326242B · 24469a | — | 3.094 ms · 2372795B · 41432a |
| string-compare | 1 ms · 21136B · 1284a | 997.6 µs · 21136B · 1284a | 220.1 µs · 21136B · 1284a | 4.55× | — | 65.37 µs · 9632B · 1585a | 1.68 ms · 296281B · 20528a | 1.141 ms · 59712B · 3431a | 2.332 ms · 50744B · 3848a | 1.786 ms · 209521B · 5520a | — | 2.374 ms · 503604B · 31846a |
| struct-tree-walk | 259.3 µs · 768B · 8a | 258.6 µs · 768B · 8a | 112.1 µs · 768B · 8a | 2.31× | — | 1.881 ns · 0B · 0a | 652.6 µs · 458378B · 5114a | 1.368 ms · 818512B · 11253a | 1.081 ms · 558960B · 6149a | 3.484 ms · 2570664B · 34797a | — | 1.248 µs · 600B · 17a |
| tail-ping-pong | 21.71 µs · 0B · 0a | 21.71 µs · 0B · 0a | 473.2 ns · 0B · 0a | 45.9× | — | 890.9 ns · 0B · 0a | 107.4 µs · 106112B · 2001a | 35.53 µs · 21856B · 85a | 109.3 µs · 13984B · 1726a | 118.8 µs · 14280B · 1731a | — | 566.9 µs · 348834B · 9016a |
| tail-sum | 22.07 µs · 0B · 0a | 21.77 µs · 0B · 0a | 669.7 ns · 0B · 0a | 32.9× | — | 302.2 ns · 0B · 0a | 107.7 µs · 106112B · 2001a | 35.69 µs · 21856B · 85a | 109.3 µs · 13984B · 1726a | 120.7 µs · 14280B · 1731a | — | 84.75 µs · 4608B · 1017a |
| typed-array-sum | 5.674 µs · 0B · 0a | 5.648 µs · 0B · 0a | 262.5 ns · 0B · 0a | 21.6× | 261 ns · 8B · 1a | 1.876 ns · 0B · 0a | 44.5 µs · 94208B · 513a | 8.389 µs · 4000B · 15a | 27.38 µs · 2080B · 238a | 17.6 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.2 µs · 18424B · 2046a | 106.2 µs · 18424B · 2046a | 1.328 µs · 18424B · 2046a | 79.2× | — | 360.6 ns · 0B · 0a | 103.5 µs · 107608B · 2188a | — | 1.002 ms · 447253B · 12735a | 427.2 µs · 199938B · 7772a | — | 102.1 µs · 13545B · 1317a |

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
