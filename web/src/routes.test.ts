import { Routes, routers } from './routes';

describe('standalone page routes', () => {
  it('renders settings outside the global root layout', () => {
    const settingsRoute = routers.routes.find(
      (route) => route.path === Routes.UserSetting,
    );
    const globalRootRoute = routers.routes.find(
      (route) =>
        route.path === Routes.Root &&
        route.children?.some(
          (child) => child.path === Routes.CompilationTemplates,
        ),
    );

    expect(settingsRoute).toBeDefined();
    expect(globalRootRoute).toBeDefined();
    expect(
      globalRootRoute?.children?.some(
        (route) => route.path === Routes.UserSetting,
      ) ?? false,
    ).toBe(false);
  });

  it('registers Profile and Preferences as Account child routes', () => {
    const settingsRoute = routers.routes.find(
      (route) => route.path === Routes.UserSetting,
    );

    expect(settingsRoute?.children).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          path: `${Routes.UserSetting}/profile`,
        }),
        expect.objectContaining({
          path: `${Routes.UserSetting}${Routes.Preferences}`,
        }),
        expect.objectContaining({
          path: Routes.UserSetting,
          element: expect.anything(),
        }),
      ]),
    );
  });
});
