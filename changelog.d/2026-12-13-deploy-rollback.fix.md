- A failed off-site backup reaches Telegram once. The backup job sent its
  own message and the Sistem page sent another ten minutes later; the job
  now writes only to the Sistem page, and messages itself only when the
  service is down and cannot.
- A release that fails its checks after install puts the previous one back
  by itself (the database too, if the previous binary cannot open it), so a
  bad deploy no longer leaves the site down until someone types the
  rollback command.
