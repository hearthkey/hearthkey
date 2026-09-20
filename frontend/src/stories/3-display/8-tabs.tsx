import { Tabs, TabsList, TabsPanel, TabsTab } from '@/components/primitive'
import { Example } from '../gallery/helpers'

export const story = {
  name: 'Tabs',
  description:
    'Related panels on one page, one at a time, with an indicator that travels to the active tab. A tab takes an optional count, which is how the access page shows how many rows each holds.',
}

export default function TabsStory() {
  return (
    <Example label="Three panels">
      <Tabs defaultValue="users">
        <TabsList>
          <TabsTab value="users" count={4}>
            Users
          </TabsTab>
          <TabsTab value="identities" count={6}>
            Identities
          </TabsTab>
          <TabsTab value="groups" count={1}>
            Groups
          </TabsTab>
        </TabsList>
        <TabsPanel value="users">Four people reach this project.</TabsPanel>
        <TabsPanel value="identities">Six machine identities reach this project.</TabsPanel>
        <TabsPanel value="groups">One group reaches this project.</TabsPanel>
      </Tabs>
    </Example>
  )
}
