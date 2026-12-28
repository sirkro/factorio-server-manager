import client from "../client";

export default {
    get: async serverId => {
        const response = await client.get(`/api/servers/${serverId}/discord`);
        return response.data;
    },
    update: async (serverId, settings) => {
        const response = await client.put(`/api/servers/${serverId}/discord`, settings);
        return response.data;
    },
    test: async serverId => {
        const response = await client.post(`/api/servers/${serverId}/discord/test`);
        return response.data;
    }
}
