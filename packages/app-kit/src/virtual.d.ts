declare module 'virtual:app-theme' 
{
  const data: {
    eventName: string;
    label: string;
    brandLine: string;
    logo: string;
    logoAspect: number;
    urls: { site: string; portal: string; leaderboard: string };
  };

  export default data;
}
