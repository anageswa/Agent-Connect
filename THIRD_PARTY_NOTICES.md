# Third-party notices

## tally-database-loader (MIT)
https://github.com/dhananjay1405/tally-database-loader — Copyright (c) 2021 Dhananjay Gokhale.

No code is copied. These Tally techniques were adopted after studying it:
- requests sent to Tally as UTF-16LE (`internal/tally/client.go`)
- company change counters `$AltMstId` / `$AltVchId` to skip unchanged data (`internal/edge/engine.go`)
- fetching whole `ALLLEDGERENTRIES` / `ALLINVENTORYENTRIES` sub-collections, including `BILLALLOCATIONS`
- bill-wise outstanding from `Voucher.AllLedgerEntries.BillAllocations` (`internal/books/billwise.go`)

MIT License text: https://github.com/dhananjay1405/tally-database-loader/blob/main/LICENSE

## Langfuse (MIT core; `/ee` folders are proprietary and not used)
https://github.com/langfuse/langfuse — AgentLayer only sends traces to a Langfuse server you run,
over its OpenTelemetry endpoint. No Langfuse code is bundled.
