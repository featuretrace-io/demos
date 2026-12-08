const path = require('path');

// The SDK lives outside this package, so Node's normal lookup never reaches
// feature-trace-demo/backend/node_modules. Always search there first.
module.exports = (options) => {
  const backendModules = path.resolve(__dirname, 'node_modules');
  const modules = options.resolve?.modules ?? ['node_modules'];
  options.resolve = {
    ...options.resolve,
    modules: [backendModules, ...modules.filter((entry) => entry !== backendModules)],
  };
  return options;
};
