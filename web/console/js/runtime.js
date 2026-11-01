// Callbacks the views need from the application shell. Keeping them in a tiny
// module avoids importing main.js from every view, which would create cycles.
export const runtime = {
  reload: async () => {},
  logout: async () => {},
};
