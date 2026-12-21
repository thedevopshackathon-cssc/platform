declare module 'virtual:app-theme' 
{
  const data: {
    eventName: string;
    label: string;
    brandLine: string;
    tagline: string;
    committee: { name: string; logo: string; logoAspect: number };
    mesh: string;
    logo: string;
    logoAspect: number;
    urls: { site: string; portal: string; leaderboard: string; whatsapp: string };
  };

  export default data;
}
