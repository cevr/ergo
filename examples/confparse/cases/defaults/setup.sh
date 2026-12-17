printf '%s\n' \
  'name = "edge"' \
  '[listen]' \
  'port = 8080' \
  '[[upstream]]' \
  'name = "a"' \
  'addr = "h:1"' \
  'backup = true' > defaults.toml
