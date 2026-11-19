* Fix `VApp.RenewLease` and `VAppTemplate.RenewLease` so that they send the lease update to VCD
  when the terms are the same as the current ones, which restarts the lease [GH-835]
