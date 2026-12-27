# RelayDAG

A local workflow runner for Linux and macOS. Give it a graph of commands, their dependencies, and a shared slot budget. A single coordinator picks work, records completed tasks and resumes interrupted runs. Written in Go using the standard library.

## Run the demo

Requires Go 1.22+ and a C compiler for the race detector used by the demo. From this directory:

```sh
go run . -plan example.json
go run . -state demo.state example.json
go run . -state demo.state example.json
```

The first command prints each task's estimated remaining critical-path cost. The second runs the project's race tests and static checks, builds its CLI, then uses that binary to validate the plan. The third should report four completed tasks and start zero commands. To run the demo again after editing the source, choose a new checkpoint path.

## Scheduling

`slots` is a reservation. A task requesting two slots holds both until its command exits. `cost` is a relative runtime estimate. RelayDAG validates all dependencies using Kahn's algorithm, then walks the topological order backwards to calculate **task cost + largest downstream cost**. The coordinator visits ready tasks by descending score and breaks ties by ID. A smaller task can fill idle slots while a higher-ranked task waits for enough capacity. This heuristic targets pipeline latency without guaranteeing a globally optimal schedule.

Only the coordinator changes resource counters or dependency state. Workers send their outcomes over a channel. A failed task blocks its descendants while independent branches finish. A later invocation retries unfinished tasks. A per-task timeout cancels its process group. Supply commands from a trusted local plan: the child runs with your user permissions.

## Crash recovery

The runner holds an advisory lock per checkpoint. After a successful command it flushes a temporary file, atomically renames it, and syncs the directory before releasing dependent work. The checkpoint binds to the parsed plan and working directory. An interruption between a command's side effect and the checkpoint can replay that command. Use idempotent work or application-level deduplication for external writes. Changing source files, inputs or environment variables requires a fresh checkpoint. Slots are cooperative accounting, not operating-system memory or CPU limits.

## Verification

```sh
go vet ./...
go test -race -count=10 ./...
```

Tests cover invalid graphs, critical-path ordering, slot backfilling, joins, failure isolation, resume, checkpoint binding, competing runners and failed persistence.

## للعرض في مقابلة

اعرض مهمتين مستقلتين، ثم مهمة ثالثة تعتمد على نجاحهما معًا. اشرح لماذا يستطيع المجدول تشغيل الأولى والثانية بالتوازي، ولماذا ينتظر حفظ نجاحهما قبل بدء الثالثة. جرّب إيقاف العرض أثناء البناء، ثم شغّله من جديد بنفس ملف الحالة وراقب أي المهام أعيد تنفيذها.

**تحدٍّ لك:** أضف بصمة لملفات الإدخال. اكتب اختبارًا يغيّر ملفًا واحدًا ويتحقق من إعادة تشغيل المهمة المتأثرة والمهام التي تعتمد عليها فقط.
