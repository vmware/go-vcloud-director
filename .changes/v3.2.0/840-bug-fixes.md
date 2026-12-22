* Fix `ParseErr` so that an error response with a body that is neither valid JSON nor XML (for example a
  plain-text `504` from a gateway) is reported with its status and raw body, instead of a bare parsing error
  such as `invalid character 'u' looking for beginning of value` [GH-840]
