* Fix path traversal ("Zip Slip") in `util.Unpack`: entries that resolve outside the extraction
  directory are now rejected, symbolic and hard links in archives are no longer extracted (an error is
  returned), and file permissions are restricted to permission bits [GH-837]

* Fix `util.SanitizedHeader` so that a `SIGN` `Authorization` header is returned with the token
  masked, instead of being logged from inside the function and dropped from the result [GH-837]
