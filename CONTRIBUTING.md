# Contributing to the ORC plugin for Sensor Tower

This repository follows the [ORC contributing guide](https://github.com/layerai/orc/blob/main/CONTRIBUTING.md):
the same Code of Conduct, pull request process and [DCO](https://developercertificate.org/) sign-off
(`git commit -s`). What is specific here:

- The plugin is a thin, read-only client of Sensor Tower's API. It maps feed sources to API
  requests and gives list responses stable item IDs; it does not interpret the data.
- Never commit API tokens or data from a Sensor Tower account. Tests run against a fake of the API.
- Problems with Sensor Tower's data or API go to Sensor Tower; problems with this plugin go to this
  repository's issues.

## License

By contributing, you agree that your contributions are licensed under the [Apache License 2.0](LICENSE).
