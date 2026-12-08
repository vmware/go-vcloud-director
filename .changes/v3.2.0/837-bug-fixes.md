* Fix path traversal ("Zip Slip") in `util.Unpack`: entries that resolve outside the extraction
  directory are now rejected, symbolic and hard links in archives are no longer extracted (an error is
  returned), and file permissions are restricted to permission bits [GH-837]

